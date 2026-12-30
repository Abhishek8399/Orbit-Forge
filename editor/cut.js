'use strict';
const $ = id => document.getElementById(id);
const el = (tag, text, cls) => {
  const n = document.createElement(tag);
  if (text !== undefined) n.textContent = text;
  if (cls) n.className = cls;
  return n;
};
const icons = {
  expand:'M9 4H4v5M15 4h5v5M4 15v5h5M20 15v5h-5',
  package:'M3 7l9-5 9 5v10l-9 5-9-5zM3 7l9 5 9-5M12 12v10M7.5 4.5l9 5',
  edit:'M4 5h16v6H4zM4 15h7v4H4zM15 15h5v4h-5z',
  cube:'M12 2L3 7v10l9 5 9-5V7zM3 7l9 5 9-5M12 12v10',
  mix:'M3 10v4M7 6v12M11 3v18M15 8v8M19 5v14M23 10v4',
  loop:'M4 12V9q0-3 3-3h13l-3-3M20 6l-3 3M20 12v3q0 3-3 3H4l3-3M4 18l3 3',
  trimL:'M6 4v16M11 7h9v10h-9',trimR:'M18 4v16M13 7H4v10h9',
  panLeft:'M3 4h18v16H3zM9 4v16',panRight:'M3 4h18v16H3zM15 4v16',
  play:'M6 4l13 8-13 8z', pause:'M8 5v14M16 5v14',
  prev:'M5 5v14M19 5L8 12l11 7z', next:'M19 5v14M5 5l11 7-11 7z',
  plus:'M12 4v16M4 12h16', close:'M5 5l14 14M19 5L5 19',
  save:'M5 3h11l5 5v13H3V3h2M7 3v7h10V4M7 21v-7h10v7',
  undo:'M9 5L3 11l6 6M4 11h10q7 0 7 8', redo:'M15 5l6 6-6 6M20 11H10q-7 0-7 8',
  export:'M12 16V3M6 9l6-6 6 6M4 14v6h16v-6',check:'M4 12l5 5L20 6',
  cut:'M9 7a3 3 0 1 1-6 0 3 3 0 1 1 6 0M9 17a3 3 0 1 1-6 0 3 3 0 1 1 6 0M8 9l12 11M8 15L20 4',
  left:'M15 5l-7 7 7 7',right:'M9 5l7 7-7 7', trash:'M3 6h18M9 6V3h6v3M6 6l1 15h10l1-15M10 10v7M14 10v7',
  video:'M3 5h13v14H3zM16 10l5-3v10l-5-3',text:'M4 7V4h16v3M12 4v16M8 20h8',
  audio:'M3 11v2M7 6v12M11 3v18M15 7v10M19 10v4M22 9v6',
  frame:'M3 9V3h6M15 3h6v6M21 15v6h-6M9 21H3v-6',
  camera:'M3 7h5l2-3h4l2 3h5v13H3zM16 13a4 4 0 1 1-8 0 4 4 0 1 1 8 0',
};
function icon(n,k) {
  n.querySelector('svg')?.remove();
  const svg=document.createElementNS('http://www.w3.org/2000/svg','svg');
  svg.setAttribute('viewBox','0 0 24 24');svg.setAttribute('width','16');svg.setAttribute('height','16');
  svg.setAttribute('aria-hidden','true');
  const path=document.createElementNS(svg.namespaceURI,'path');
  for (const [key,val] of Object.entries({d:icons[k],fill:k==='play'?'currentColor':'none',stroke:'currentColor','stroke-width':1.8,'stroke-linecap':'round','stroke-linejoin':'round'})) path.setAttribute(key,val);
  svg.append(path);n.prepend(svg);
}
document.querySelectorAll('[data-icon]').forEach(n=>icon(n,n.dataset.icon));
const boot=window.orbitProject||{};
const canvas=document.querySelector('canvas'),ctx=canvas.getContext('2d',{alpha:false});
const library=new Map(), historyBack=[], historyNext=[], activity=[];
const clone=o=>JSON.parse(JSON.stringify(o));
let project={format:'16:9',fps:24,clips:[],film:null}, selected=0, pos=0,tab='Picture',dirty=false;
let loopClip=false;
let running=false, busy=false, start=0, raf=0, ac, master, recording, lastClip=-1;
const clamp=(n,a,b)=>Math.max(a,Math.min(b,n));
const chosen=()=>project.clips[selected];
const duration=c=>c.out-c.in;
const total=()=>project.clips.reduce((t,c)=>t+duration(c),0);
const offset=i=>project.clips.slice(0,i).reduce((t,c)=>t+duration(c),0);
const fmt=t=>[Math.floor(t/60),Math.floor(t%60)].map(n=>String(n).padStart(2,'0')).join(':')+'.'+String(Math.floor(t*100+1e-6)%100).padStart(2,'0');
const frame=()=>1/project.fps;
function notify(text,error=false) {
  $('notice').textContent=text;
  $('notice').style.color=error?'var(--bad)':'';
  activity.unshift({time:fmt(pos),text});activity.splice(30);
  if (tab==='Activity') inspector();
}
function fail(e){notify(e.message||String(e),true)}
function snapshot() {return {project:clone(project),selected,pos,reel:{name:boot.name,fps:boot.fps,film:boot.film,layers:boot.layers}}}
function remember() {
  historyBack.push(snapshot());historyBack.splice(0,Math.max(0,historyBack.length-60));
  historyNext.length=0;dirty=true;$('state').textContent='Unsaved changes';
  $('undo').disabled=false;$('redo').disabled=true;
}
function restore(src,dest) {
  if(!src.length||busy)return;
  pause();dest.push(snapshot());const prior=src.pop();({project,selected,pos}=prior);Object.assign(boot,prior.reel);dirty=true;
  refresh();notify(src===historyBack?'Undid last edit':'Redid last edit');
}
function blank(name,title,begin,end) {
  return {name,title,in:begin,out:end,zoom:100,x:0,y:0,rotate:0,opacity:100,
    brightness:100,contrast:100,saturation:100,hue:0,blur:0,gain:100,motion:0,
    fit:'Fit',background:'#101821',plate:'',overlay:'',overlaySize:32,overlayX:70,overlayY:20,
    caption:'',fontSize:6,textY:84,ink:'#ffffff',track:'',trackIn:0,trackGain:60,fade:0,
    yaw:0,pitch:0,lift:0,turn:0,lightAngle:36,keyPower:100,exposure:100,dolly:100,
    animation:library.get(name)?.model?.names[0]||'',tempo:100,expression:'Rest',emotionWeight:85,
    blink:true,lips:true,shadow:true,resolution:1};
}
function locate(t) {
  let n=0;
  for (const [i,c] of project.clips.entries()) {
    const end=n+duration(c);
    if(t<end-1e-7||i===project.clips.length-1)return {clip:c,i,local:clamp(t-n,0,duration(c))};
    n=end;
  }
  return {};
}
function seek(t,follow=true) {
  pos=clamp(Number(t)||0,0,total());
  $('toggleKey')?.updateLabel();
  const here=locate(pos);
  if(follow&&here.clip&&here.i!==selected){selected=here.i;if(workspace==='Scene'){targetId='camera';mediaList();keyTrack()}inspector();mark()}
  $('now').textContent=fmt(pos);$('scrub').value=pos;
  $('playFrame').textContent='F '+Math.max(0,Math.min(Math.floor(pos*project.fps+.00001),Math.ceil(total()*project.fps)-1));
  $('needle').style.left=(100*pos/(total()||1))+'%';
  if(running&&$('zoom').value>1) {
    const pane=$('scroller'),x=pane.scrollWidth*pos/total();
    if(x>pane.scrollLeft+pane.clientWidth||x<pane.scrollLeft)pane.scrollLeft=x-50;
  }
  const target=workspace==='Scene'?activeObject(chosen())||chosen():chosen();
  if(target?.keys?.length){
    const pose=sampleKeys(target,nowIn(chosen()),target===chosen()?cameraKeys:objectKeys);
    for(const input of document.querySelectorAll('#fields [data-channel]'))input.showPose(pose);
  }
  sync(here);paint();
}
function audioEngine(){
  if(!ac){
    ac=new AudioContext({sampleRate:48000});master=ac.createGain();recording=ac.createMediaStreamDestination();
    master.connect(ac.destination);master.connect(recording);
  }
  if(ac.state==='suspended')ac.resume().catch(fail);
}
function sync({clip:c,local=0,i}) {
  const active=new Map();
  if(c){active.set(c.name,[c.in+local,c.gain/100]);if(c.track)active.set(c.track,[c.trackIn+local,c.trackGain/100])}
  syncMix(c,local,active);
  for(const [name,a] of library){
    if(a.kind==='photo'||a.kind==='model')continue;
    const media=a.el,pair=active.get(name);
    if(!pair||pair[0]>=a.duration+.01){if(!media.paused)media.pause();continue}
    const [time,volume]=pair;
    if(!running||i!==lastClip||Math.abs(media.currentTime-time)>.14) {
      const target=clamp(time,0,Math.max(0,a.duration-.015));
      if(Math.abs(media.currentTime-target)>.001)media.currentTime=target;
    }
    if(running&&!a.gain) {
      const source=ac.createMediaElementSource(media);a.gain=ac.createGain();source.connect(a.gain);a.gain.connect(master);
    }
    if(a.gain)a.gain.gain.value=volume;
    if(running&&media.paused&&time<a.duration)media.play().catch(e=>{if(e.name!=='AbortError'){pause();fail(e)}});
    if(!running&&!media.paused)media.pause();
  }
  lastClip=i;
}
function pause() {
  running=false;cancelAnimationFrame(raf);
  stopMix();
  for(const a of library.values())if(a.kind!=='photo'&&a.kind!=='model')a.el.pause();
  icon($('play'),'play');$('play').setAttribute('aria-label','Play');
}
function tick(t) {
  if(!running)return;
  if(loopClip&&!busy&&chosen()&&(t-start)/1000>=offset(selected)+duration(chosen()))start=t-offset(selected)*1000;
  seek((t-start)/1000);
  if(pos>=total()){pause();if(busy)endCapture();return}
  raf=requestAnimationFrame(tick);
}
function play() {
  if(running){pause();return}
  if(!chosen())return;
  audioEngine();
  if(pos>=total()-1e-5)seek(loopClip&&!busy?offset(selected):0);
  running=true;start=performance.now()-pos*1000;
  icon($('play'),'pause');$('play').setAttribute('aria-label','Pause');seek(pos);
  raf=requestAnimationFrame(tick);
}
function imageLayer(a,fit,x,y,w,h,angle=0) {
  if(!a||a.kind==='sound'||a.kind==='video'&&a.el.readyState<2)return;
  const sw=a.el.videoWidth||a.el.naturalWidth,sh=a.el.videoHeight||a.el.naturalHeight;
  if(!sw||!sh)return;
  const k=(fit==='Fill'?Math.max:Math.min)(w/sw,h/sh);
  ctx.save();ctx.translate(x,y);ctx.rotate(angle*Math.PI/180);
  ctx.drawImage(a.el,-sw*k/2,-sh*k/2,sw*k,sh*k);ctx.restore();
}
function paint() {
  const {clip,local}=locate(pos),w=canvas.width,h=canvas.height;
  const c=clip&&poseAt(clip,clip.in+local);
  ctx.fillStyle=c?.background||'#080b10';ctx.fillRect(0,0,w,h);
  if(!c)return;
  if(c.studioGlow){
    const light=ctx.createRadialGradient(w*.52,h*.33,0,w*.5,h*.5,Math.max(w,h)*.65);
    light.addColorStop(0,'#9ee7ff73');light.addColorStop(.46,'#648bd53a');light.addColorStop(1,'#02071f96');
    ctx.fillStyle=light;ctx.fillRect(0,0,w,h);
  }
  imageLayer(library.get(c.plate),'Fill',w/2,h/2,w,h);
  ctx.save();
  ctx.filter='brightness('+c.brightness+'%) contrast('+c.contrast+'%) saturate('+c.saturation+'%) hue-rotate('+c.hue+'deg) blur('+c.blur+'px)';
  ctx.globalAlpha=c.opacity/100;
  const elapsed=c.in+local-(c.fxStart??c.in),span=(c.fxEnd??c.out)-(c.fxStart??c.in);
  const scale=(c.zoom+c.motion*elapsed/span)/100;
  const source=library.get(c.name),model=liveModel(c);
  if(model){
    const track=library.get(c.track);
    let energy=0;
    if(track?.peaks?.length){
      const rate=track.peaks.length/track.duration,idx=Math.floor((c.trackIn+local)*rate),radius=Math.max(1,Math.floor(rate*.042));
      for(let k=-radius;k<=radius;k++)energy+=(track.peaks[idx+k]||0)*(1-Math.abs(k)/radius)/radius;
    }
    const picture=model.draw(c.in+local-(c.liveFirst||0),{...c,renderSize:busy?Math.max(w,h):0},Math.max(energy,voiceLevel()));
    const side=scale*(model.portrait?h:(c.fit==='Fill'?Math.max(w,h):Math.min(w,h)));
    ctx.save();ctx.translate(w*(.5+c.x/100),h*(.5+c.y/100));ctx.rotate(c.rotate*Math.PI/180);
    const width=side*picture.width/picture.height;
    ctx.drawImage(picture,-width/2,-side/2,width,side);ctx.restore();
  }else imageLayer(source,c.fit,w*(.5+c.x/100),h*(.5+c.y/100),w*scale,h*scale,c.rotate);
  ctx.restore();
  compositeTracks(w,h);
  imageLayer(library.get(c.overlay),'Fit',w*c.overlayX/100,h*c.overlayY/100,w*c.overlaySize/100,h*c.overlaySize/100);
  if(c.caption) {
    ctx.save();const size=Math.round(Math.min(w,h)*c.fontSize/100);
    ctx.font='650 '+size+'px "Segoe UI", "Nirmala UI", sans-serif';
    ctx.textAlign='center';ctx.textBaseline='middle';ctx.fillStyle=c.ink;ctx.strokeStyle='#0a0c15cc';ctx.lineWidth=Math.max(2,size*.13);ctx.lineJoin='round';
    const lines=c.caption.split('\n').slice(0,5);
    lines.forEach((line,i)=>{const y=h*c.textY/100+(i-(lines.length-1)/2)*size*1.32;
      ctx.strokeText(line,w/2,y,w*.9);ctx.fillText(line,w/2,y,w*.9)});
    ctx.restore();
  }
  if(c.fade>0){
    ctx.fillStyle='rgba(0,0,0,'+clamp(1-Math.min(elapsed,span-elapsed)/c.fade,0,1)+')';ctx.fillRect(0,0,w,h);
  }
}
function waitEvent(target,event) {
  return new Promise((resolve,reject)=>{
    const done=()=>{clearTimeout(timer);target.removeEventListener(event,ok);target.removeEventListener('error',bad)};
    const ok=()=>{done();resolve()};const bad=()=>{done();reject(Error('Media could not be decoded. Use H.264, WAV, PNG or JPEG.'))};
    const timer=setTimeout(bad,15000);target.addEventListener(event,ok);target.addEventListener('error',bad);
  });
}
async function pcmPeaks(a){
  const h=new DataView(await a.blob.slice(0,44).arrayBuffer());
  if(h.byteLength!==44||h.getUint32(0)!==0x52494646||h.getUint16(20,true)!==1||
    h.getUint16(34,true)!==16||h.getUint32(36)!==0x64617461)throw Error('Waveform unavailable for this large source.');
  const size=2*1024*1024,step=Math.max(1,Math.ceil((a.blob.size-44)/2/24000));
  const peaks=new Float32Array(Math.ceil((a.blob.size-44)/2/step));
  for(let at=44;at<a.blob.size;at+=size){
    const samples=new Int16Array(await a.blob.slice(at,at+size).arrayBuffer());
    for(let i=0;i<samples.length;i++){
      const k=Math.floor(((at-44)/2+i)/step);
      peaks[k]=Math.max(peaks[k],Math.abs(samples[i])/32768);
    }
  }
  a.peaks=peaks;a.audio=peaks.some(v=>v>.001);
}
async function loadAsset(name,blob,kind,bank=library){
  if(bank.has(name))return bank.get(name);
  if(kind==='model'){
    notify('Preparing the 3D model…');
    const model=await Orbit3D.load(blob);
    const asset={name,blob,model,kind,el:{},duration:model.duration,thumbs:new Map()};
    bank.set(name,asset);return asset;
  }
  const url=URL.createObjectURL(blob),media=kind==='photo'?new Image():el(kind==='sound'?'audio':'video');
  try{
    if(kind!=='photo'){media.preload='auto';media.playsInline=true}
    const ready=waitEvent(media,kind==='photo'?'load':'loadeddata');media.src=url;await ready;
    const a={name,blob,kind,el:media,url,duration:kind==='photo'?3:media.duration,thumbs:new Map()};
    if(!Number.isFinite(a.duration)||a.duration<=0)throw Error('Media has no finite duration.');
    if(kind!=='photo')media.onseeked=paint;
    bank.set(name,a);
    if(kind!=='photo'&&blob.size>=70000000){
      a.waveState='Analyzing audio';
      pcmPeaks(a).then(()=>{a.waveState=''}).catch(()=>{a.waveState='Waveform unavailable'}).finally(()=>{if(library.get(a.name)===a)timeline()});
    }else if(kind!=='photo'){
      const audioCtx=new OfflineAudioContext(1,1,24000);
      blob.arrayBuffer().then(b=>audioCtx.decodeAudioData(b)).then(buffer=>{
        const samples=buffer.getChannelData(0),step=Math.max(1,Math.ceil(samples.length/12000));
        a.peaks=[];
        for(let i=0;i<samples.length;i+=step){
          let peak=0;for(let j=i;j<Math.min(samples.length,i+step);j++)peak=Math.max(peak,Math.abs(samples[j]));
          a.peaks.push(peak);
        }
        a.audio=a.peaks.some(v=>v>.001);timeline();
      }).catch(()=>{a.audio=false;timeline()});
    }
    return a;
  }catch(e){URL.revokeObjectURL(url);throw e}
}
async function thumbnails(a){
  if(a.kind==='sound')return;
  if(a.model){
    const thumb=el('canvas');thumb.width=thumb.height=128;
    for(const c of project.clips.filter(c=>c.name===a.name)){
      thumb.getContext('2d').drawImage(a.model.draw(c.in,c),0,0,128,128);
      a.thumbs.set(c.in,thumb.toDataURL('image/png'));
    }
    mediaList();timeline();return;
  }
  const source=a.kind==='video'?el('video'):a.el;
  if(a.kind==='video'){source.muted=true;const ready=waitEvent(source,'loadeddata');source.src=a.url;await ready}
  const thumb=el('canvas');thumb.width=160;thumb.height=90;
  const context=thumb.getContext('2d');
  for (const c of project.clips.filter(c=>c.name===a.name)){
    if(a.kind==='video'){
      const at=Math.min(a.duration-.02,c.in+duration(c)*.45);
      if(Math.abs(source.currentTime-at)>.01){const ready=waitEvent(source,'seeked');source.currentTime=at;await ready}
    }
    context.drawImage(source,0,0,160,90);a.thumbs.set(c.in,thumb.toDataURL('image/jpeg',.78));
  }
  if(a.kind==='video'){source.removeAttribute('src');source.load()}
  mediaList();timeline();
}
function thumbnail(c){const m=library.get(c.name)?.thumbs;return m?.get(c.in)||m?.values().next().value}
function choose(i) {
  if(busy)return;
  pause();selected=i;
  const c=chosen();seek(offset(i)+Math.min(.23,duration(c)*.35),false);
  if(workspace==='Scene'){targetId='camera';mediaList();keyTrack()}
  inspector();mark();
}
function mark() {
  document.querySelectorAll('[data-clip]').forEach(n=>{
    const on=Number(n.dataset.clip)===selected;
    n.classList.toggle('active',on);n.classList.toggle('selected',on);
    n.setAttribute('aria-pressed',String(on));
  });
  $('earlier').disabled=selected<=0;$('later').disabled=selected>=project.clips.length-1;
}
function button(text,fn,cls='sub'){
  const b=el('button',text,cls);b.onclick=fn;return b;
}
function mediaList() {
  const root=$('items');root.replaceChildren();
  if(workspace==='Scene')return sceneTree(root);
  const addRow=(name,c,i)=>{
    const a=library.get(c.name);
    const b=button('',()=>workspace==='Mixer'&&a&&a.kind!=='model'?addMixAsset(a):i<0?appendAsset(a):choose(i),'asset');
    const thumb=el('span',undefined,'thumb'),pic=thumbnail(c);
    if(pic)thumb.style.backgroundImage='url("'+pic+'")';else icon(thumb,a?.kind==='sound'?'audio':'video');
    const info=el('span');info.append(el('strong',name),el('small',i<0?(workspace==='Mixer'?'Add at playhead':'Add to cut'):fmt(duration(c))));
    if(i>=0)thumb.append(el('span',String(i+1).padStart(2,'0'),'mediaNumber'));
    b.append(thumb,info);b.dataset.clip=i;root.append(b);
  };
  project.clips.forEach((c,i)=>addRow(c.title,c,i));
  for(const a of library.values())if(!a.stem&&!project.clips.some(c=>c.name===a.name))addRow(a.name,blank(a.name,a.name,0,a.duration),-1);
  $('info').textContent=library.size?'Drop a GLB, clip, photo or sound here.':'Import video, audio, photos, GLB models or a project.';
  mark();
}
const waveObserver=new IntersectionObserver(entries=>{
  for(const entry of entries){
    const b=entry.target;
    if(entry.isIntersecting&&!b.firstChild)b.renderWave();
    if(!entry.isIntersecting)b.replaceChildren();
  }
},{root:$('scroller'),rootMargin:'0px 350px'});
function timeRuler(){
  const root=$('ticks'),len=total(),scale=Number($('zoom').value);
  root.replaceChildren();
  const count=Math.min(1000,Math.max(3,Math.floor($('scroller').clientWidth*scale/96)));
  for(let i=0;i<count;i++)root.append(el('span',fmt(i*len/count).slice(0,len/count<1?8:5)));
}
function timeline(){
  const len=total(),n=project.clips.length;
  $('count').textContent=n+' clip'+(n===1?'':'s');$('length').textContent=fmt(len);
  $('rate').textContent=project.fps+' fps';$('scrub').max=len||1;
  for(const k of ['ticks','strip','titles','audioTrack'])$(k).replaceChildren();
  waveObserver.disconnect();
  $('zoom').max=Math.min(256,Math.max(8,Math.ceil(len*project.fps*4/Math.max(300,$('scroller').clientWidth))));
  $('sequence').style.width=(Number($('zoom').value)*100)+'%';
  timeRuler();
  $('clearSolo').hidden=!cues().some(t=>t.solo);
  project.clips.forEach((c,i)=>{
    const segment=button('',()=>choose(i),'segment'),label=el('span',c.title);
    segment.append(label);segment.dataset.clip=i;segment.ariaLabel='Select '+c.title;
    const url=thumbnail(c);if(url)segment.style.backgroundImage='url("'+url+'")';
    const title=button(c.caption,()=>{choose(i);tab='Title';inspector()},'titleClip');title.ariaLabel='Edit title for '+c.title;
    const sound=button('',()=>{choose(i);tab='Audio';inspector()},'soundClip');sound.ariaLabel='Edit sound for '+c.title;
    const a=library.get(c.track||c.name);
    const stems=c.dialogueGain!==undefined&&!c.track?['Dialogue.wav','Effects.wav'].map(k=>library.get((c.stemPrefix||'')+k)):[];
    const visible=stems.length?stems:[a];
    sound.renderWave=()=>{
    if(!visible.some(s=>s?.peaks)&&visible.some(s=>s?.waveState)){
      sound.append(el('span',visible.find(s=>s?.waveState).waveState));return;
    }
    const wave=el('canvas');wave.width=Math.min(1200,Math.max(48,Math.round(sound.clientWidth*2)));wave.height=48;
    const g=wave.getContext('2d');g.fillStyle='#68cdd6';
    for(let x=0;x<wave.width;x++){
      const t=(c.track?c.trackIn:c.in)+x*duration(c)/wave.width;
      let f=0;
      for(const [j,s] of visible.entries()){
        const peak=s?.peaks?.[Math.floor(t/s.duration*s.peaks.length)]||0;
        f=Math.max(f,stems.length?peak*(j?c.effectsGain:c.dialogueGain)/100:peak);
      }
      const h=Math.min(23,Math.pow(f,.65)*28*(c.track?c.trackGain:c.gain)/100);
      g.fillRect(x,24-h,1,Math.max(1,h*2));
    }
    sound.append(wave);
    };waveObserver.observe(sound);
    for(const b of [segment,title,sound])b.style.width=100*duration(c)/len+'%';
    $('strip').append(segment);$('titles').append(title);$('audioTrack').append(sound);
  });
  keyTrack();mixTimeline();mark();
}
function refresh(){
  for(const c of project.clips)c.id??=crypto.randomUUID();
  selected=clamp(selected,0,Math.max(0,project.clips.length-1));
  $('project').textContent=project.film?.title||chosen()?.title||'New edit';
  $('format').value=project.format;
  const [w,h]=resolution(project.format,project.format==='1:1'?1080:1920);
  $('frameSize').textContent=w+' × '+h;
  canvas.width=w;canvas.height=h;$('picture').style.setProperty('--ratio',w/h);
  $('empty').hidden=!!chosen();$('picture').hidden=!chosen();
  for (const id of ['export','save','collect','review','play','still','back','forward','trimL','trimR','split','remove','scrub'])$(id).disabled=!chosen();
  $('undo').disabled=!historyBack.length;$('redo').disabled=!historyNext.length;
  initializeSpaces();mediaList();timeline();inspector();seek(pos,false);
}
function change(kind) {
  if(!chosen()||busy)return;
  pause();
  const c=chosen(),i=selected,list=project.clips;
  const point=Math.round((c.in+pos-offset(i))*project.fps)/project.fps;
  if(['split','trimL','trimR'].includes(kind)&&(point-c.in<frame()-.0001||c.out-point<frame()-.0001))return notify('Place the playhead at least one frame inside this clip.',true);
  if(kind==='earlier'&&!i||kind==='later'&&i===list.length-1)return;
  remember();
  switch(kind){
    case 'split':
      c.fxStart??=c.in;c.fxEnd??=c.out;pos=offset(i)+point-c.in;
      list.splice(i+1,0,{...clone(c),id:crypto.randomUUID(),in:point,trackIn:c.trackIn+point-c.in,title:c.title+' · B'});c.out=point;selected++;break;
    case 'trimL':c.trackIn+=point-c.in;c.in=point;pos=offset(i);break;
    case 'trimR':c.out=point;pos=offset(i)+duration(c)-frame();break;
    case 'remove':list.splice(i,1);selected=Math.max(0,Math.min(i,list.length-1));pos=offset(selected);break;
    case 'earlier':case 'later':selected+=kind==='earlier'?-1:1;list.splice(i,1);list.splice(selected,0,c);pos=offset(selected);break;
  }
  refresh();notify(({split:'Split clip',trimL:'Trimmed start',trimR:'Trimmed end',remove:'Removed clip',earlier:'Moved earlier',later:'Moved later'})[kind]+' · '+c.title);
}
