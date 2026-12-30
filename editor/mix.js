// Independent cue players allow overlapping takes, even when they share a file.
const lanes=['Overlay','Voice','Sound'];
const cuePlayers=new Map();
let focusCue='',mixTab='Tracks',voiceDraft={text:'',voice:'hf_alpha',emotion:'warm',pace:1,mastering:'studio'},voiceBusy=false;
let externalVoices=[],useProfile=false,profileName='default',profileLanguage='hi',audition;
async function voiceRequest(endpoint,payload){
  const response=await fetch(endpoint,{method:'POST',headers:{'Content-Type':'application/json','X-Orbit-Request':'voice'},body:JSON.stringify(payload)});
  if(!response.ok)throw Error(await response.text());return response;
}
const cues=()=>project.cues||[];
const focusTrack=()=>cues().find(t=>t.id===focusCue);
const atPlayhead=t=>pos>=t.start&&pos<t.start+t.length;
const anySolo=()=>cues().some(t=>t.solo&&!t.muted&&t.start<total());
const laneGain=t=>t.muted||anySolo()&&!t.solo?0:t.gain/100;
function checkStudioData(p){
  if(!Array.isArray(p?.clips))throw Error('Missing project clips.');
  for(const c of p.clips){
    if(!c)throw Error('Empty clip.');checkSceneData(c);
    for(const k of ['dialogueGain','effectsGain'])if(c[k]!==undefined&&(!Number.isFinite(c[k])||c[k]<0||c[k]>160))throw Error('Invalid stem mix.');
  }
  if(p.cues===undefined)return;
  if(!Array.isArray(p.cues)||p.cues.length>256||new Set(p.cues.map(t=>t?.id)).size!==p.cues.length)throw Error('Invalid mixer tracks.');
  for(const c of p.cues){
    if(!c||!lanes.includes(c.lane)||typeof c.name!=='string'||typeof c.id!=='string')throw Error('Invalid media track.');
    for(const [k,lo,hi] of [['start',0,86400],['length',.001,86400],['source',0,86400],['gain',0,160],['pan',-100,100],
        ['fade',0,10],['scale',5,200],['x',0,100],['y',0,100],['opacity',0,100]]){
      if(!Number.isFinite(c[k])||c[k]<lo||c[k]>hi)throw Error('Invalid track setting '+k);
    }
  }
}
async function loadStems(layers){
  for(const [id,key] of [['Dialogue.wav','voice'],['Effects.wav','effects']]){
    const a=await loadAsset(id,new Blob([bytes64(layers[key])],{type:'audio/wav'}),'sound');
    a.stem=true;delete layers[key];
  }
}
function stopMix(){for(const player of cuePlayers.values())player.el.pause()}
function fadeLevel(t,when=pos){
  const at=t.source+when-t.start;
  return t.fade?clamp(Math.min(at-(t.fadeIn??t.source),(t.fadeOut??t.source+t.length)-at)/t.fade,0,1):1;
}
function syncMix(c,local,active){
  const solo=anySolo();
  if(c&&c.dialogueGain!==undefined&&library.get((c.stemPrefix||'')+'Dialogue.wav')?.stem){
    // Keep the picture advancing even though the separate stems supply its sound.
    active.set(c.name,[c.in+local,0]);
    active.set((c.stemPrefix||'')+'Dialogue.wav',[c.in+local,c.gain*c.dialogueGain/10000]);
    active.set((c.stemPrefix||'')+'Effects.wav',[c.in+local,c.gain*c.effectsGain/10000]);
  }
  if(solo)for(const pair of active.values())pair[1]=0;
  for(const [id,p] of cuePlayers){
    if(!cues().some(x=>x.id===id&&x.name===p.name)){
      p.el.pause();p.el.removeAttribute('src');p.gain?.disconnect();p.pan?.disconnect();cuePlayers.delete(id);
    }
  }
  for(const t of cues()){
    const a=library.get(t.name);
    if(!a||a.kind==='photo'||a.model)continue;
    let p=cuePlayers.get(t.id);
    if(!atPlayhead(t)||t.muted){p?.el.pause();continue}
    if(!p){
      const media=el(a.kind==='sound'?'audio':'video');
      media.playsInline=true;media.preload='auto';media.onseeked=paint;media.onloadeddata=paint;media.src=a.url;
      p={el:media,name:t.name,kind:a.kind};cuePlayers.set(t.id,p);
    }
    const media=p.el,time=t.source+pos-t.start;
    if(time>=a.duration){media.pause();continue}
    if(Math.abs(media.currentTime-time)>(running?.11:.002))media.currentTime=time;
    if(running&&!p.gain){
      p.gain=ac.createGain();p.pan=ac.createStereoPanner();
      ac.createMediaElementSource(media).connect(p.gain).connect(p.pan).connect(master);
    }
    if(p.gain){p.gain.gain.value=laneGain(t)*fadeLevel(t);p.pan.pan.value=t.pan/100}
    if(!running)media.pause();
    else if(media.paused)media.play().catch(e=>{if(e.name!=='AbortError'){pause();fail(e)}});
  }
}
function voiceLevel(){
  let energy=0;
  for(const t of cues()){
    if(t.lane!=='Voice'||!atPlayhead(t)||!laneGain(t))continue;
    const a=library.get(t.name);if(!a?.peaks)continue;
    const start=Math.floor((t.source+pos-t.start)/a.duration*a.peaks.length);
    for(let i=start;i<start+6;i++)energy=Math.max(energy,a.peaks[i]||0);
  }
  return energy;
}
function compositeTracks(w,h){
  for(const t of cues()){
    if(t.lane!=='Overlay'||!atPlayhead(t)||t.muted)continue;
    const a=library.get(t.name),source=a?.kind==='photo'?a:cuePlayers.get(t.id);
    if(!source)continue;
    ctx.save();ctx.globalAlpha=t.opacity/100*fadeLevel(t);
    imageLayer(source,'Fit',w*t.x/100,h*t.y/100,w*t.scale/100,h*t.scale/100);ctx.restore();
  }
}
function addMixAsset(a,kind,at=pos){
  if(!chosen()||busy)return;
  if(cues().length>=256){notify('This project already has 256 independent layers.',true);return}
  pause();remember();workspace='Mixer';mixTab='Tracks';focusCue=crypto.randomUUID();
  const lane=kind||(a.kind==='sound'?'Sound':'Overlay');
  const start=clamp(Math.round(at*project.fps)/project.fps,0,Math.max(0,total()-frame()));
  const t={id:focusCue,lane,name:a.name,start,source:0,length:Math.min(a.duration,total()-start),
    gain:lane==='Overlay'?0:90,pan:0,muted:false,solo:false,fade:0,scale:37,x:72,y:26,opacity:100};
  (project.cues??=[]).push(t);refresh();
  notify('Added '+a.name+' at '+fmt(start)+(t.length<a.duration-.03?' · Trimmed at the end of the cut.':''));
}
function splitCue(t){
  if(!t||pos-t.start<frame()||t.start+t.length-pos<frame())return notify('Place the playhead inside this layer.',true);
  const rate=t.lane==='Overlay'?project.fps:48000;
  const d=Math.round((pos-t.start)*rate)/rate;
  if(d<=0||d>=t.length)return;
  remember();focusCue=crypto.randomUUID();
  t.fadeIn??=t.source;t.fadeOut??=t.source+t.length;
  project.cues.push({...t,id:focusCue,start:t.start+d,source:t.source+d,length:t.length-d});t.length=d;refresh();
}
function cueButton(t,row){
  const b=button('',()=>{},'cue '+t.lane.toLowerCase());
  b.classList.toggle('focused',focusCue===t.id);b.classList.toggle('muted',!!t.muted);
  b.ariaLabel=t.lane+' '+t.name;b.title=t.name;
  b.style.left=100*t.start/total()+'%';b.style.width=100*Math.min(t.length,total()-t.start)/total()+'%';
  const grip=side=>{const e=el('i');e.dataset.edge=side;b.append(e)};
  grip('in');b.append(el('span',t.name));grip('out');
  const a=library.get(t.name);
  if(a?.peaks){
    const wave=el('canvas');wave.width=500;wave.height=26;const g=wave.getContext('2d');
    g.fillStyle='#a0f9e9';
    for(let x=0;x<500;x++){
      const n=Math.floor((t.source+t.length*x/500)/a.duration*a.peaks.length);
      const h=Math.min(13,Math.pow(a.peaks[n]||0,.65)*15);g.fillRect(x,13-h,1,h*2);
    }
    b.append(wave);
  }
  let drag;
  const focus=()=>{focusCue=t.id;mixTab='Tracks';pause();inspector();mixTimeline()};
  b.onclick=e=>{if(e.detail===0)focus()};
  b.onpointerdown=e=>{
    if(e.button||busy)return;
    pause();b.setPointerCapture(e.pointerId);
    drag={x:e.clientX,edge:e.target.dataset.edge,origin:clone(t),changed:false};
  };
  b.onpointermove=e=>{
    if(!drag)return;
    const dx=e.clientX-drag.x;
    if(Math.abs(dx)<3&&!drag.changed)return;
    if(!drag.changed){remember();drag.changed=true}
    const dt=Math.round(dx/row.clientWidth*total()*project.fps)/project.fps,q=drag.origin;
    if(drag.edge==='in'){
      const shift=clamp(dt,-Math.min(q.start,q.source),q.length-frame());
      t.start=q.start+shift;t.source=q.source+shift;t.length=q.length-shift;
    }else if(drag.edge==='out')t.length=clamp(q.length+dt,frame(),Math.min(total()-q.start,a?.kind==='photo'?total():(a?.duration||q.length)-q.source));
    else t.start=clamp(q.start+dt,0,Math.max(0,total()-q.length));
    b.style.left=100*t.start/total()+'%';b.style.width=100*t.length/total()+'%';sync(locate(pos));paint();
  };
  b.onlostpointercapture=()=>{if(drag){drag=null;focus()}};
  row.append(b);
}
function mixTimeline(){
  const root=$('mixRows'),labels=$('mixLabels');root.replaceChildren();labels.replaceChildren();
  if(workspace!=='Mixer')return;
  for(const lane of lanes){
    const rows=[];
    function newRow(){
      const row=el('div',undefined,'trackRow');
      labels.append(el('div',lane+(rows.length?' '+(rows.length+1):'')));root.append(row);
      rows.push({row,end:0});return rows.at(-1);
    }
    const added=cues().filter(t=>t.lane===lane&&t.start<total()).sort((a,b)=>a.start-b.start);
    if(!added.length)newRow().row.append(el('small',lane==='Voice'?'Generate or import a voiceover':lane==='Sound'?'Add audio from Media':'Add video or a photo'));
    for(const cue of added){
      const slot=rows.find(r=>r.end<=cue.start+.00001)||newRow();
      cueButton(cue,slot.row);slot.end=cue.start+cue.length;
    }
  }
}
function mixControls(root,tabs,c){
  for(const tabName of ['Tracks','Voice','Levels']){
    const b=button(tabName,()=>{mixTab=tabName;inspector()},'');
    b.setAttribute('aria-pressed',String(tabName===mixTab));tabs.append(b);
  }
  if(!c){root.append(el('p','Start with a picture clip or create a scene.'));return}
  const update=()=>{sync(locate(pos));paint();timeline()};
  if(mixTab==='Voice'){voicePanel(root);return}
  const outside=cues().filter(t=>t.start>=total());
  for(const cue of outside)root.append(button('Restore '+cue.name+' to cut',()=>{
    remember();cue.start=Math.max(0,total()-cue.length);cue.length=Math.min(total(),cue.length);focusCue=cue.id;refresh();
  }));
  if(mixTab==='Levels'){
    root.append(el('h3','Clip mix'));
    field(root,c,'gain',controls.Audio.gain,update);
    if(c.dialogueGain!==undefined){
      field(root,c,'dialogueGain',['Dialogue',0,160,1,'%'],update);
      field(root,c,'effectsGain',['Effects',0,160,1,'%'],update);
    }
    if(c.track)field(root,c,'trackGain',controls.Audio.trackGain,update);
    for(const t of cues()){root.append(el('h3',t.name));field(root,t,'gain',[t.lane,0,160,1,'%'],update)}
    return;
  }
  const t=focusTrack(),pick=el('select');pick.ariaLabel='Active layer';pick.append(new Option('Choose a layer',''));
  cues().forEach((x,i)=>pick.append(new Option((i+1)+' · '+x.name,x.id)));
  pick.value=t?.id||'';pick.onchange=()=>{focusCue=pick.value;mixTimeline();inspector()};root.append(pick);
  if(!t){
    root.append(el('p','Click a photo, video or sound in Media to add it at the playhead. Drag a layer to reposition it or drag an edge to trim.'),
      button('Create voiceover',()=>{mixTab='Voice';inspector()},'primary'),button('Import media',()=>$('files').click()));
    return;
  }
  const group=el('div',undefined,'partBar');
  for(const [key,text] of [['muted','Mute'],['solo','Solo']]){
    const b=button(text,()=>{remember();t[key]=!t[key];update();inspector()});b.setAttribute('aria-pressed',String(t[key]));group.append(b);
  }
  root.append(group);
  if(library.get(t.name)?.kind==='sound')field(root,t,'lane',['Track',['Sound','Voice']],update);
  field(root,t,'start',['Start',0,Math.max(0,total()-t.length),.01,'s'],update);
  if(t.lane==='Overlay'){
    for(const [k,label,lo,hi] of [['scale','Scale',5,200],['x','Horizontal',0,100],['y','Vertical',0,100],['opacity','Opacity',0,100]])field(root,t,k,[label,lo,hi,1,'%'],update);
  }
  if(library.get(t.name)?.kind!=='photo'){
    field(root,t,'gain',['Level',0,160,1,'%'],update);field(root,t,'pan',['Stereo pan',-100,100,1,'%'],update);
  }
  field(root,t,'fade',['Fade',0,Math.min(10,t.length/2),.01,'s'],update);
  root.append(button('Split layer at playhead',()=>splitCue(t)),button('Remove layer',()=>{remember();project.cues=cues().filter(x=>x!==t);focusCue='';refresh()}));
}
function voicePanel(root){
  const available=hostReady||location.hostname==='127.0.0.1'&&location.protocol==='http:';
  const local=!hostReady&&available;
  if(local){
    const choice=el('select');choice.ariaLabel='Speech engine';
    choice.append(new Option('Built-in · Offline','local'),new Option('VoiceStudio · Local profiles','profiles'));
    choice.value=useProfile?'profiles':'local';
    choice.onchange=()=>{useProfile=choice.value==='profiles';inspector()};
    root.append(choice);
  }
  if(useProfile&&local){
    root.append(el('p','Use a profile you have permission to use. Requests go to VoiceStudio on this computer. Check its active model and license.'),button('Load local profiles',async()=>{
      try{
        externalVoices=await (await voiceRequest('/voice/profiles',{})).json();
        profileName=externalVoices[0].voice_id;inspector();notify('Loaded '+externalVoices.length+' VoiceStudio profiles.');
      }catch(e){fail(e)}
    }));
  }
  const input=el('textarea');input.ariaLabel='Voiceover text';input.placeholder='Write a line in Hindi or English';input.rows=3;
  input.maxLength=500;input.value=voiceDraft.text;input.oninput=()=>voiceDraft.text=input.value;root.append(input);
  const select=el('select');select.ariaLabel='Voice';
  for(const id of 'hf_alpha hf_beta hm_omega hm_psi af_heart af_bella af_sarah am_michael am_adam am_echo bf_emma bm_george'.split(' ')){
    const name=id.split('_')[1];select.append(new Option(({h:'Hindi',a:'English US',b:'English UK'})[id[0]]+' · '+name[0].toUpperCase()+name.slice(1),id));
  }
  if(local&&useProfile){
    select.replaceChildren();
    for(const v of externalVoices)select.append(new Option(v.name,v.voice_id));
    select.value=profileName;select.onchange=()=>profileName=select.value;
    const language=el('select');language.ariaLabel='Speech language';
    language.append(new Option('Hindi','hi'),new Option('English','en'));
    language.value=profileLanguage;language.onchange=()=>profileLanguage=language.value;
    root.append(select,language);
  }else{select.value=voiceDraft.voice;select.onchange=()=>voiceDraft.voice=select.value;root.append(select)}
  const emotion=el('select');emotion.ariaLabel='Delivery';
  for(const mood of ['warm','neutral','happy','excited','calm','sad','angry','urgent','afraid','surprised','curious','whisper'])emotion.append(new Option(mood[0].toUpperCase()+mood.slice(1),mood));
  emotion.value=voiceDraft.emotion;emotion.onchange=()=>voiceDraft.emotion=emotion.value;if(!useProfile)root.append(emotion);
  const preset=el('select');preset.ariaLabel='Voice mastering';
  for(const [id,name] of [['studio','Studio · Balanced'],['warm','Warm · Storytelling'],['clear','Clear · Dialogue'],['raw','Raw · Bypass']])preset.append(new Option(name,id));
  preset.value=voiceDraft.mastering;preset.onchange=()=>voiceDraft.mastering=preset.value;
  root.append(el('h3','VoiceStudio mastering'),preset);
  const speed=el('input');speed.type='range';speed.min=.75;speed.max=1.3;speed.step=.05;speed.value=voiceDraft.pace;
  const label=el('label','Pace'),output=el('output',voiceDraft.pace+'×');label.append(output,speed);
  speed.oninput=()=>{voiceDraft.pace=+speed.value;output.textContent=speed.value+'×'};root.append(label);
  const synthesize=async preview=>{
    if(voiceBusy)return;
    if(!voiceDraft.text.trim())return notify('Write a line to speak.',true);
    const request={...voiceDraft},start=pos,dest=project;
    if(local&&useProfile)Object.assign(request,{engine:'voicestudio',voice:profileName,language:profileLanguage,emotion:''});
    audition?.el.pause();
    pause();voiceBusy=true;make.disabled=true;make.textContent='Generating…';notify('Creating the voiceover on this computer…');
    try{
      let blob;
      if(hostReady){
        const r=await tool('orbit_voice',{session,...request});blob=new Blob([bytes64(r.wav)],{type:'audio/wav'});
      }else{
        blob=await (await voiceRequest('/voice',request)).blob();
      }
      const name='Voice-'+crypto.randomUUID().slice(0,8)+'.wav';
      const a=await loadAsset(name,blob,'sound');a.take=blob;
      if(preview){
        audition=a;mediaList();await a.el.play();notify('Audition · '+request.mastering+' · '+fmt(a.duration));
      }else if(dest===project&&!busy)addMixAsset(a,'Voice',start);
      else{mediaList();notify('The new voice is ready in Media.')}
    }catch(e){fail(e)}
    finally{voiceBusy=false;if(workspace==='Mixer')inspector()}
  };
  const make=button(voiceBusy?'Generating…':'Generate at playhead',()=>synthesize(false),'primary');
  const listen=button('Audition voice',()=>synthesize(true));
  make.disabled=listen.disabled=voiceBusy||!available||local&&useProfile&&!externalVoices.length;
  root.append(listen,make);
  if(audition&&library.get(audition.name)===audition){
    audition.el.controls=true;audition.el.style.width='100%';
    root.append(audition.el,button('Insert audition at playhead',()=>{audition.el.pause();addMixAsset(audition,'Voice',pos)}));
  }
  if(!available)root.append(el('p','Start Open-Studio.cmd from the Windows package to enable local synthesis. You can also import a recording.'));
  root.append(button('Import recording',()=>$('files').click()));
  for(const a of library.values())if(a.take)root.append(button('Save '+a.name,()=>download(a.take,a.name)));
}
