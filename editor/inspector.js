const controls={
 Picture:{fit:['Frame',['Fit','Fill']],zoom:['Scale',10,260,1,'%'],x:['Horizontal',-100,100,1,'%'],y:['Vertical',-100,100,1,'%'],rotate:['Rotation',-180,180,1,'°'],opacity:['Opacity',0,100,1,'%'],motion:['End zoom',0,80,1,'%'],fade:['Fade in and out',0,2,.05,' s'],background:['Backdrop','color']},
 Color:{brightness:['Light',10,200,1,'%'],contrast:['Contrast',10,200,1,'%'],saturation:['Saturation',0,220,1,'%'],hue:['Hue',-180,180,1,'°'],blur:['Soft focus',0,16,.5,' px']},
 Title:{caption:['Title or subtitle','textarea'],fontSize:['Type size',2,16,.25,'%'],ink:['Text color','color'],textY:['Vertical',5,95,1,'%']},
 Audio:{gain:['Clip volume',0,160,1,'%'],trackGain:['Extra track',0,120,1,'%']},
 Layers:{overlaySize:['Image scale',5,160,1,'%'],overlayX:['Image X',0,100,1,'%'],overlayY:['Image Y',0,100,1,'%']},
 '3D':{yaw:['Orbit',-180,180,1,'°'],pitch:['Tilt',-89,89,1,'°'],dolly:['Camera zoom',30,400,1,'%'],lift:['Lift',-180,180,1,'%'],turn:['Turntable',-180,180,1,'°/s'],tempo:['Motion speed',0,200,1,'%'],lightAngle:['Key direction',-180,180,1,'°'],keyPower:['Key intensity',0,300,1,'%'],exposure:['Exposure',20,250,1,'%'],expression:['Expression',['Rest','Smile','Sad','Surprised','Angry']],emotionWeight:['Expression weight',0,100,1,'%']}
};
function field(parent,target,key,descriptor,after=()=>{paint();timeline()}) {
  const [name,type,max,step,units]=descriptor, label=el('label',name);
  const numeric=typeof type==='number',select=Array.isArray(type);
  const input=el(select?'select':type==='textarea'?'textarea':'input');
  input.name=key;input.setAttribute('aria-label',name);
  let out;
  if(select){
    for(const value of type){const option=el('option',value||'None');option.value=value;input.append(option)}
  }else if(numeric){
    input.type='range';input.min=type;input.max=max;input.step=step;
    out=el('output',String(+Number(target[key]).toFixed(3))+units);label.append(out);
  }else if(type==='textarea'){input.maxLength=500;input.rows=2}
  else input.type=type;
  input.value=target[key]??'';
  let changed=false;
  input.oninput=()=>{
    if(!changed){remember();changed=true}
    target[key]=numeric?Number(input.value):input.value;
    if(out)out.textContent=input.value+units;
    after();
  };
  input.onchange=()=>{changed=false;notify('Changed '+name.toLowerCase()+' · '+chosen().title)};
  label.append(input);parent.append(label);
}
function inspector() {
  const root=$('fields'),tabs=$('tabs'),c=chosen();
  root.replaceChildren();tabs.replaceChildren();
  $('selected').textContent=c?c.title:'Inspector';$('index').textContent=c?(selected+1)+' / '+project.clips.length:'';
  if(workspace==='Scene')return sceneControls(root,tabs,c);
  if(workspace==='Mixer')return mixControls(root,tabs,c);
  if(!c){root.append(el('p','Select a clip to adjust its picture and sound.'));return}
  for(const k of [...Object.keys(controls),'Acting','Activity']){
    const b=button(k,()=>{tab=k;inspector()},'');b.setAttribute('aria-pressed',String(k===tab));tabs.append(b);
    if(k===tab&&tabs.scrollWidth>tabs.clientWidth)tabs.scrollLeft=b.offsetLeft-tabs.offsetLeft;
  }
  if(tab==='Activity'){
    if(window.parent!==window)root.append(button('Sync Claude edits',()=>syncClaude().catch(fail)));
    root.append(el('h3','Edit history'));
    for(const entry of activity)root.append(el('p',entry.time+'   '+entry.text));
    return;
  }
  if(tab==='3D'){
    const model=liveModel(c);
    if(!model){root.append(el('p','Import a self-contained GLB with geometry, embedded textures and optional animation.'),button('Import 3D model',()=>$('files').click()));return}
    root.append(el('p',model.triangles.toLocaleString()+' triangles · '+model.bones+' bones · '+model.morphs+' face and shape controls'));
    if(model.names.length)field(root,c,'animation',['Motion',['',...model.names]]);
    if(!model.morphs)root.append(el('p','Expression and speech controls require matching face shapes in this model.'));
    for(const [key,name] of [['blink','Auto blink'],['lips','Mouth from audio'],['shadow','Floor shadow']]){
      const label=el('label',name),input=el('input');input.type='checkbox';input.checked=c[key];input.name=key;
      input.onchange=()=>{remember();c[key]=input.checked;paint()};label.append(input);root.append(label);
    }
  }
  if(tab==='Acting'){
    const f=project.film,sh=f?.shots.find(s=>s.id===c.shot);
    if(!sh){root.append(el('p','Import a film project to direct the cast and lens.'));return}
    root.append(el('p',sh.beat||sh.id));
    const tell=()=>{$('state').textContent='3D render needed';project.needsRender=true};
    if(sh.camera){field(root,sh.camera,'fov',['Lens angle',12,95,1,'°'],tell)}
    const sky=f.sets?.[sh.set]?.sky;
    if(sky)field(root,sky,'top',['Sky color','color'],tell);
    for(const person of sh.people||[]){
      root.append(el('h3',person.id));
      field(root,person,'face',['Expression',['neutral','happy','excited','sad','angry','curious','surprised','warm','afraid','focused']],tell);
      field(root,person,'action',['Opening action',person.seat?['sit','stand','idle']:person.travel?['walk','run']:['idle','wave','nod','point','jump']],tell);
    }
    for(const line of sh.dialogue||[]){
      root.append(el('h3',line.speaker+' · Dialogue'));
      field(root,line,'text',['Spoken line','textarea'],tell);
      field(root,line,'emotion',['Delivery',['neutral','warm','excited','happy','sad','angry','urgent','calm','afraid','surprised','curious','whisper']],tell);
    }
    root.append(button('Save 3D project',()=>downloadJSON(f,'film.json')));
    if(hostReady)root.append(button('Render updated shots',()=>renderFromHost().catch(fail),'primary'));
    root.append(el('p','Acting and camera edits require a fresh 3D render. Titles and grading preview immediately.'));
    return;
  }
  if(tab==='Layers'||tab==='Audio'){
    const names=[...library.values()].filter(a=>a.kind===(tab==='Layers'?'photo':'sound')).map(a=>a.name);
    if(!names.length)root.append(button(tab==='Layers'?'Import a photo':'Import a sound',()=>$('files').click()));
    if(tab==='Layers'){
      field(root,c,'plate',['Background image',['',...names]]);
      field(root,c,'overlay',['Image overlay',['',...names]]);
    }else{
      field(root,c,'track',['Extra sound',['',...names]],()=>{c.trackIn=0;sync(locate(pos));timeline()});
      const voice=library.get(c.track||c.name);
      root.append(el('p',voice?.audio?'Audio signal detected. Listen for clarity and timing.':'No waveform available for this source.'));
    }
  }
  if(tab==='Color'){
    for(const [name,values] of [['Warm evening',[105,109,118,-8]],['Monochrome',[102,119,0,0]]]){
      root.append(button(name,()=>{remember();[c.brightness,c.contrast,c.saturation,c.hue]=values;paint();inspector();notify(name+' grade applied')}));
    }
  }
  for(const [key,info] of Object.entries(controls[tab]))field(root,c,key,info,()=>{paint();if(tab==='Audio')sync(locate(pos));timeline()});
  root.append(button('Reset '+tab.toLowerCase(),()=>{
    remember();const defaultClip=blank(c.name,c.title,c.in,c.out);
    const keys=Object.keys(controls[tab]);if(tab==='Layers')keys.push('plate','overlay');if(tab==='Audio')keys.push('track');
    for(const k of keys)c[k]=defaultClip[k];refresh();notify('Reset '+tab.toLowerCase());
  }));
}
function download(blob,name){
  const link=el('a');link.href=URL.createObjectURL(blob);link.download=name;
  document.body.append(link);link.click();link.remove();setTimeout(()=>URL.revokeObjectURL(link.href),30000);
}
function downloadJSON(data,name){download(new Blob([JSON.stringify(data,null,2)],{type:'application/json'}),name)}
async function saveEdit(){
  const snapshot=JSON.stringify(project),takes=[];
  const used=new Set([...cues().map(t=>t.name),...project.clips.flatMap(c=>[c.name,c.track])]);
  let embedded=0,external=0;
  for(const name of used){
    const blob=library.get(name)?.take;if(!blob)continue;
    if(embedded+blob.size>9000000){download(blob,name);external++;continue}
    const wav=new Uint8Array(await blob.arrayBuffer());let text='';
    for(let i=0;i<wav.length;i+=16384)text+=String.fromCharCode(...wav.subarray(i,i+16384));
    takes.push({name,data:btoa(text)});embedded+=blob.size;
  }
  const data=JSON.stringify({orbitCut:1,project:JSON.parse(snapshot),takes});
  const file=new Blob([data],{type:'application/json'});
  if(file.size>16000000){notify('Edit exceeds 16 MB. Split the project into shorter sections.',true);return}
  download(file,'orbit-edit.json');
  if(snapshot===JSON.stringify(project)){dirty=false;$('state').textContent='Edit downloaded'}
  notify(external?'Keep the separate voice WAV downloads and original media with the edit.':takes.length?'Generated voices saved in the edit. Keep the original footage.':'Keep the original files with this edit for reopening.');
}
function modal(title,...children){
  pause();$('dialogTitle').textContent=title;$('sheet').replaceChildren(...children);
  if(!$('window').open)$('window').showModal();
}
function checks(){
  const issues=[];
  for(const [i,c] of project.clips.entries()){
    const label=(i+1)+' · '+c.title+' — ',source=library.get(c.name);
    if(!source||!source.model&&source.kind!=='photo'&&c.out>source.duration+.05)issues.push(label+'media missing or too short');
    if(c.opacity<5)issues.push(label+'picture is almost invisible');
    if(c.caption&&(c.textY>90||c.textY<10))issues.push(label+'text near the frame edge');
    if(c.caption.split('\n').length>5)issues.push(label+'only five lines of text are visible');
    if(c.gain>100||c.track&&c.gain+c.trackGain>150)issues.push(label+'high gain, check for clipping');
    if(c.gain===0&&!c.track)issues.push(label+'muted');
    for(const x of [c.plate,c.overlay,c.track])if(x&&!library.has(x))issues.push(label+'missing '+x);
  }
  for(const [i,t] of cues().entries()){
    const a=library.get(t.name),name='Layer '+(i+1)+' · '+t.name;
    if(!a)issues.push(name+' — import the missing source');
    else if(a.kind!=='photo'&&t.source+t.length>a.duration+.05)issues.push(name+' — the recording is too short');
    if(t.start+t.length>total()+.001)issues.push(name+' — extends beyond the picture cut');
  }
  if(cues().some(t=>t.solo))issues.push('Solo is on. Other audio will be silent in the export.');
  if(project.needsRender)issues.push('The actor or camera settings have changed. Render the 3D project before final delivery.');
  return issues;
}
function review(){
  const issues=checks(), summary=el('div');
  summary.append(el('h3',project.clips.length+' shots · '+fmt(total())+' · '+canvas.width+' × '+canvas.height),
    el('p',issues.length?issues.length+' items to check':'No missing media, invalid trims or obvious gain issues detected.'));
  for(const msg of issues)summary.append(el('p',msg));
  const list=el('div');list.className='reviewShots';
  project.clips.forEach((c,i)=>{
    const b=button('',()=>{$('window').close();choose(i)},'asset');
    const img=el('span',undefined,'thumb');if(thumbnail(c))img.style.backgroundImage='url("'+thumbnail(c)+'")';
    const text=el('span',c.title+' · '+fmt(duration(c)));text.append(el('small',c.caption||project.film?.shots.find(sh=>sh.id===c.shot)?.dialogue?.map(l=>l.text).join(' ')||'No title'));
    b.append(img,text);list.append(b);
  });
  modal('Review the cut',summary,list,el('p','Play the cut to confirm performance, lip timing, framing and sound. Automated checks cannot judge the acting.'),button('Play from start',()=>{$('window').close();seek(0);play()},'primary'));
}
let recorder,parts=[],aborted=false;
function endCapture(){
  if(recorder?.state==='recording')recorder.stop();
}
function exportDialog(){
  const type=window.MediaRecorder&&['video/mp4;codecs=avc1.42E01E,mp4a.40.2','video/mp4','video/webm;codecs=vp9,opus','video/webm'].find(t=>MediaRecorder.isTypeSupported(t));
  const saveFrame=button('Download current frame · PNG',()=>$('still').click());
  if(!type||!canvas.captureStream){modal('Export',el('p','This host cannot record video. Open the offline editor in a current desktop browser.'),saveFrame,button('Download edit',saveEdit));return}
  const ext=type.includes('mp4')?'mp4':'webm';
  const startBtn=button('Record '+ext.toUpperCase(),async()=>{
    try{
      audioEngine();await ac.resume();
      const stream=canvas.captureStream(project.fps);
      stream.addTrack(recording.stream.getAudioTracks()[0].clone());
      recorder=new MediaRecorder(stream,{mimeType:type,videoBitsPerSecond:8000000,audioBitsPerSecond:192000});
      const progress=el('progress');progress.max=total();progress.value=0;
      const cancel=button('Cancel recording',()=>{aborted=true;pause();endCapture()});
      $('sheet').replaceChildren(el('p','Recording in real time. Keep this window in front.'),progress,cancel);
      $('close').disabled=true;busy=true;aborted=false;parts=[];document.body.classList.add('busy');seek(0);
      const timer=setInterval(()=>{progress.value=pos},100);
      recorder.ondataavailable=e=>{if(e.data.size)parts.push(e.data)};
      recorder.onerror=e=>{aborted=true;fail(e.error);endCapture()};
      recorder.onstop=()=>{
        clearInterval(timer);stream.getTracks().forEach(t=>t.stop());
        busy=false;document.body.classList.remove('busy');$('close').disabled=false;
        if(!aborted&&parts.length){
          download(new Blob(parts,{type:recorder.mimeType}),'orbit-cut.'+ext);
          notify('Recording complete. Review the downloaded '+ext.toUpperCase()+'.');
        }else notify('Recording stopped. The edit is unchanged.');
        parts=[];$('window').close();
      };
      const a=library.get(chosen().name);
      if(a.el.seeking)await waitEvent(a.el,'seeked');
      paint();recorder.start(1000);play();
    }catch(e){busy=false;document.body.classList.remove('busy');$('close').disabled=false;$('window').close();fail(e)}
  },'primary');
  modal('Export cut',el('p',canvas.width+' × '+canvas.height+' · '+project.fps+' fps target · '+fmt(total())),
    el('p','This records the live picture and mix at playback speed. A busy device may drop frames.'),...checks().map(s=>el('p',s)),startBtn,saveFrame,button('Save editable timeline',saveEdit));
}
function appendAsset(a){
  pause();remember();
  if(a.kind==='model')tab='3D';
  if(a.kind==='sound'&&chosen()){chosen().track=a.name;chosen().trackIn=0;tab='Audio';if(library.get(chosen().name)?.model)chosen().out=chosen().in+a.duration}
  else if(a.kind==='photo'&&tab==='Layers'&&chosen())chosen().overlay=a.name;
  else{
    project.clips.push(blank(a.name,a.name,0,a.duration));selected=project.clips.length-1;pos=offset(selected);
    if(a.model?.portrait)Object.assign(chosen(),{dolly:150,lift:-30,yaw:-8,background:'#22334b',expression:'Smile',emotionWeight:40});
  }
  refresh();notify('Added '+a.name);thumbnails(a).catch(fail);
}
function checkProject(p){
  checkStudioData(p);
  if(!p||!['9:16','16:9','1:1','4:5'].includes(p.format)||!Number.isInteger(p.fps)||p.fps<1||p.fps>120||!Array.isArray(p.clips)||!p.clips.length||p.clips.length>4096)throw Error('Invalid project format, fps or clips.');
  const defaults=blank('','',0,1);
  for(const c of p.clips){
    if(!c||typeof c.name!=='string'||typeof c.title!=='string'||!Number.isFinite(c.in)||!Number.isFinite(c.out)||c.in<0||c.in>=c.out||c.out>86400)throw Error('Invalid clip or trim.');
    for(const [key,value] of Object.entries(defaults))if(typeof c[key]!==typeof value||typeof value==='number'&&!Number.isFinite(c[key]))throw Error('Invalid field '+key);
    for(const section of Object.values(controls))for(const [k,[,min,max]] of Object.entries(section)){
      if(typeof min==='number'&&(c[k]<min||c[k]>max))throw Error('Invalid value for '+k);
    }
  }
  if(p.film)checkFilm(p.film);
}
function checkFilm(f){
  if(f?.version!==2||!Array.isArray(f.shots)||!f.shots.length||f.shots.some(s=>typeof s?.id!=='string'||s.dialogue&&!Array.isArray(s.dialogue)||s.people&&!Array.isArray(s.people)))throw Error('Expected an Orbit Forge v2 film with shots.');
}
async function importFiles(files){
  pause();
  const items=Array.from(files);
  for(const file of items.filter(f=>!f.name.toLowerCase().endsWith('.json'))){
    try{
      const kind=file.name.toLowerCase().endsWith('.glb')?'model':file.type.startsWith('audio/')?'sound':file.type.startsWith('image/')?'photo':file.type.startsWith('video/')?'video':'';
      if(!kind||file.type.includes('svg'))throw Error('Choose a raster photo, video, audio or JSON file.');
      if(library.has(file.name))throw Error(file.name+' is already loaded. Use a distinct filename.');
      const a=await loadAsset(file.name,file,kind);
      if(cues().some(c=>c.name===file.name)||project.clips.some(c=>[c.name,c.plate,c.overlay,c.track].includes(file.name))){refresh();thumbnails(a).catch(fail);notify('Relinked '+file.name)}
      else if(workspace==='Mixer'&&a.kind!=='model'&&chosen())addMixAsset(a);
      else appendAsset(a);
    }catch(e){fail(e)}
  }
  for(const file of items.filter(f=>f.name.toLowerCase().endsWith('.json'))){
    try{
      if(file.size>16000000)throw Error('Edit is larger than 16 MB.');
      const doc=JSON.parse(await file.text());
      if(doc.orbitCut===1){
        checkProject(doc.project);await prepareScenes(doc.project);
        if(doc.takes!==undefined&&(!Array.isArray(doc.takes)||doc.takes.length>256))throw Error('Invalid project voice list.');
        for(const take of doc.takes||[]){
          if(!/^Voice-[a-f0-9]{8}\.wav$/.test(take.name)||typeof take.data!=='string')throw Error('Invalid saved voice.');
          if(library.has(take.name))continue;
          const bytes=bytes64(take.data);
          if(new TextDecoder().decode(bytes.slice(0,4))!=='RIFF'||new TextDecoder().decode(bytes.slice(8,12))!=='WAVE')throw Error('Expected an embedded WAV recording.');
          const wav=new Blob([bytes],{type:'audio/wav'});(await loadAsset(take.name,wav,'sound')).take=wav;
        }
        remember();project=doc.project;selected=pos=0;
        refresh();notify(checks().length?'Project loaded. Review missing media and relink by importing the original filenames.':'Edit loaded.');
      }else{
        checkFilm(doc);remember();project.film=doc;project.clips.forEach((c,i)=>c.shot=doc.shots[i]?.id);
        project.needsRender=true;tab='Acting';refresh();notify('3D project loaded. Select Acting to direct a shot.');
      }
    }catch(e){fail(e)}
  }
}
function on(id,fn){$(id).onclick=fn}
on('add',()=>workspace==='Scene'?newScene():$('files').click());on('empty',()=>$('files').click());
$('files').onchange=e=>{importFiles(e.target.files).catch(fail);e.target.value=''};
document.addEventListener('dragover',e=>e.preventDefault());
document.addEventListener('drop',e=>{e.preventDefault();if(!busy)importFiles(e.dataTransfer.files).catch(fail)});
on('undo',()=>restore(historyBack,historyNext));on('redo',()=>restore(historyNext,historyBack));
on('save',saveEdit);on('review',review);on('export',exportDialog);on('close',()=>$('window').close());
$('window').oncancel=e=>{if(busy)e.preventDefault()};
on('play',play);on('back',()=>{pause();seek(pos-frame())});on('forward',()=>{pause();seek(pos+frame())});
on('guide',()=>{$('safe').hidden=!$('safe').hidden;$('guide').setAttribute('aria-pressed',String(!$('safe').hidden))});
on('still',()=>{pause();paint();canvas.toBlob(b=>{if(b)download(b,'orbit-frame-'+Math.round(pos*project.fps)+'.png');else fail(Error('The frame could not be encoded.'))})});
$('zoom').oninput=e=>$('sequence').style.width=(e.target.value*100)+'%';
$('scrub').oninput=e=>{pause();seek(+e.target.value)};
$('format').onchange=e=>{remember();project.format=e.target.value;refresh();notify('Canvas changed to '+project.format)};
for(const id of ['split','trimL','trimR','earlier','later','remove'])on(id,()=>change(id));
document.addEventListener('keydown',e=>{
  if(busy||$('window').open||e.target.matches('textarea,input,select,[contenteditable]'))return;
  const action=(e.ctrlKey||e.metaKey)?({z:e.shiftKey?'redo':'undo',y:'redo',s:'save'})[e.key.toLowerCase()]:
    ({ArrowLeft:'back',ArrowRight:'forward',s:'split',i:'trimL',o:'trimR',Delete:'remove',' ':'play'})[e.key];
  if(action&&!(e.key===' '&&e.target.closest('button'))){e.preventDefault();$(action).click()}
});
window.addEventListener('beforeunload',e=>{if(dirty&&!hostReady){e.preventDefault();e.returnValue=true}});
