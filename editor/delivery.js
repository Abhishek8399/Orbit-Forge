// Frame-stepped local delivery. The native encoder receives exactly one
// picture and its corresponding 48 kHz stereo block per request.
const pcmAt=(frame,fps)=>Math.floor(frame*48000/fps);
const resolution=(format,edge)=>{
  const [x,y]=format.split(':').map(Number),s=edge/Math.max(x,y);
  return [Math.round(x*s/2)*2,Math.round(y*s/2)*2];
};
async function audioReader(a){
  const file=a.blob;
  if(!file)throw Error('Missing audio data for '+a.name);
  // Native stems use a canonical WAV header. Read them in 2-second windows.
  if(a.stem){
    const h=new DataView(await file.slice(0,44).arrayBuffer());
    if(h.byteLength!==44||h.getUint32(0)!==0x52494646||h.getUint16(20,true)!==1||h.getUint16(22,true)!==2||
       h.getUint32(24,true)!==48000||h.getUint16(34,true)!==16||h.getUint32(36)!==0x64617461)
      throw Error('Expected a stereo 48 kHz stem for '+a.name);
    let start=-1,pcm;
    return async (offset,n)=>{
      if(start<0||offset<start||offset+n>start+pcm.length/2){
        start=offset;pcm=new Int16Array(await file.slice(44+offset*4,44+(offset+Math.max(96000,n))*4).arrayBuffer());
      }
      return (i,ch)=>(pcm[2*(offset-start+i)+ch]||0)/32768;
    };
  }
  const context=new OfflineAudioContext(2,1,48000);
  let buf;
  try{buf=await context.decodeAudioData(await file.arrayBuffer())}
  catch(e){
    if(a.kind==='video'&&a.el.audioTracks?.length===0)return async()=>()=>0;
    throw Error('Cannot decode the audio in '+a.name+'. Mute this source or choose a file with supported audio.');
  }
  const l=buf.getChannelData(0),r=buf.numberOfChannels===1?l:buf.getChannelData(1);
  return async offset=>(i,ch)=>(ch?r:l)[offset+i]||0;
}
function mixMaster(){
  const events=[],solo=anySolo(),readers=new Map();
  const add=(name,time,source,seconds,gain,track)=>{
    const a=library.get(name);
    if(!gain||!a||!['video','sound'].includes(a.kind))return;
    events.push({a,first:Math.round(time*48000),end:Math.round((time+seconds)*48000),source:Math.round(source*48000),gain,track});
  };
  let t=0;
  if(!solo)for(const c of project.clips){
    const d=duration(c);
    if(c.dialogueGain!==undefined){
      add((c.stemPrefix||'')+'Dialogue.wav',t,c.in,d,c.gain*c.dialogueGain/10000);
      add((c.stemPrefix||'')+'Effects.wav',t,c.in,d,c.gain*c.effectsGain/10000);
    }else add(c.name,t,c.in,d,c.gain/100);
    if(c.track)add(c.track,t,c.trackIn,d,c.trackGain/100);
    t+=d;
  }
  for(const c of cues())add(c.name,c.start,c.source,c.length,laneGain(c),c);
  return async(first,end)=>{
    const values=new Float32Array((end-first)*2),pcm=new Int16Array(values.length);
    for(const e of events){
      const start=Math.max(e.first,first),stop=Math.min(e.end,end);
      if(stop<=start)continue;
      if(!readers.has(e.a))readers.set(e.a,await audioReader(e.a));
      const get=await readers.get(e.a)(e.source+start-e.first,stop-start);
      const pan=(e.track?.pan||0)/100,angle=(pan<0?1+pan:pan)*Math.PI/2;
      const cos=Math.cos(angle),sin=Math.sin(angle);
      for(let s=start;s<stop;s++){
        const gain=e.gain*(e.track?fadeLevel(e.track,s/48000):1),idx=(s-first)*2;
        const l=get(s-start,0),r=get(s-start,1);
        values[idx]+=gain*(pan<=0?l+r*cos:l*cos);
        values[idx+1]+=gain*(pan<=0?r*sin:r+l*sin);
      }
    }
    for(let i=0;i<pcm.length;i++)pcm[i]=Math.round(clamp(values[i],-1,1)*32767);
    return pcm;
  };
}
async function frameReady(here){
  const clips=[library.get(here.clip.name),...cues().filter(t=>atPlayhead(t)&&t.lane==='Overlay'&&!t.muted).map(t=>cuePlayers.get(t.id))];
  for(const a of clips){
    if(a?.kind!=='video')continue;
    if(a.el.readyState<1)await waitEvent(a.el,'loadedmetadata');
  }
  sync(here);
  for(const a of clips){
    if(a?.kind!=='video')continue;
    if(a.el.seeking)await waitEvent(a.el,'seeked');
    if(a.el.readyState<2)await waitEvent(a.el,'loadeddata');
    if(a.el.error)throw Error('A required video could not be decoded.');
  }
}
async function exportMaster(){
  const errors=deliveryErrors();if(errors.length)throw Error(errors[0]);
  if(busy)return;
  const fps=project.fps,count=Math.ceil(total()*fps-1e-7);
  const [width,height]=resolution(project.format,Number($('quality').value));
  const progress=el('progress'),status=el('p','Preparing media…');
  let job='',cancelled=false;
  const cancel=button('Cancel render',()=>{cancelled=true;cancel.disabled=true;status.textContent='Canceling…'});
  const post=async(action,body,extra={})=>{
    const r=await fetch('/master/'+action,{method:'POST',headers:{'X-Orbit-Request':'master','X-Orbit-Job':job,...extra},body});
    if(!r.ok)throw Error(await r.text());
    return r;
  };
  const old={pos,selected,targetId};
  pause();busy=true;document.body.classList.add('busy');$('close').disabled=true;
  progress.max=count;progress.value=0;$('sheet').replaceChildren(status,progress,cancel);
  try{
    const start=await post('start',JSON.stringify({width,height,fps,frames:count}));
    job=(await start.json()).job;
    const mix=mixMaster();
    canvas.width=width;canvas.height=height;
    for(let i=0;i<count;i++){
      if(cancelled)break;
      pos=i/fps;const here=locate(pos);
      status.textContent='Rendering frame '+(i+1)+' of '+count+' · '+width+' × '+height;
      $('now').textContent=fmt(pos);$('needle').style.left=(100*pos/total())+'%';
      sync(here);await frameReady(here);paint();
      const audio=await mix(pcmAt(i,fps),pcmAt(i+1,fps));
      const rgba=ctx.getImageData(0,0,width,height).data;
      await post('frame',new Blob([rgba,audio]),{'X-Orbit-Frame':String(i)});
      progress.value=i+1;
    }
    if(cancelled){notify('Render canceled. Your edit is unchanged.');return}
    cancel.disabled=true;status.textContent='Checking the encoded frame count…';
    const result=await post('finish');job='';
    if(+result.headers.get('X-Orbit-Frames')!==count)throw Error('Encoded frame count mismatch.');
    download(await result.blob(),'orbit-master.mp4');
    notify('Master ready · '+count+' frames · '+width+' × '+height);
  }finally{
    if(job)await post('cancel').catch(e=>console.warn('Encoder cleanup:',e.message));
    busy=false;document.body.classList.remove('busy');$('close').disabled=false;$('window').close();
    pos=old.pos;selected=old.selected;targetId=old.targetId;refresh();
  }
}
function masterControls(blockers){
  const group=el('div',undefined,'masterControls');
  if(location.hostname!=='127.0.0.1'||location.protocol!=='http:'){
    group.append(el('p','Open Studio with the local launcher for frame-by-frame MP4 delivery.'));return group;
  }
  const quality=el('select');quality.id='quality';quality.ariaLabel='Master resolution';
  for(const edge of [1280,1920,2560,3840]){
    const [w,h]=resolution(project.format,edge);
    if(w*h>3840*2160)continue;
    quality.append(new Option(w+' × '+h,edge));
  }
  quality.value='1920';
  const make=button('Render master',()=>exportMaster().catch(fail),'primary');
  make.disabled=!!blockers.length;
  group.append(el('h3','MP4 master · frame by frame'),quality,make);
  return group;
}
