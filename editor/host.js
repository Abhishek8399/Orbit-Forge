let hostReady=false, rpcId=0, hostSource='', revision=0, syncing=false, session='';
const calls=new Map();
function send(message){
  window.parent.postMessage({jsonrpc:'2.0',...message},hostSource&&hostSource!=='null'?hostSource:'*');
}
function rpc(method,params,timeout=12000){
  return new Promise((resolve,reject)=>{
    const id=++rpcId;
    const timer=setTimeout(()=>{calls.delete(id);reject(Error('Host did not respond. Try the offline editor.'))},timeout);
    calls.set(id,{resolve,reject,timer});send({id,method,params});
  });
}
async function tool(name,args={}){
  const result=await rpc('tools/call',{name,arguments:args},name==='orbit_voice'?120000:30000);
  if(result.isError)throw Error(result.content?.[0]?.text||'Host declined the edit');
  return result.structuredContent;
}
async function applyAction(a){
  if(!a||typeof a.op!=='string'||busy)return false;
  if(a.clipId&&chosen()?.id!==a.clipId)throw Error('Selection changed. Select the original clip before retrying.');
  const n=a.op==='select'&&typeof a.value==='string'?project.clips.findIndex(c=>c.id===a.value):a.value;
  switch(a.op){
    case 'workspace':if(!['Edit','Scene','Mixer'].includes(n))throw Error('Unknown workspace.');changeSpace(n);break;
    case 'newScene':newScene();break;
    case 'addShape':if(!shapes.includes(n)||!chosen()||!liveModel(chosen()))throw Error('Choose a 3D scene and a supported shape.');changeSpace('Scene');addShape(chosen(),n);break;
    case 'setPart':{
      const obj=activeObject(chosen());
      if(!obj)throw Error('Select or add a part first.');
      if(a.field==='color'&&typeof n==='string'&&/^#[0-9a-f]{6}$/i.test(n)){remember();obj.color=n}
      else{
        const bounds={x:[-2,2],y:[-2,2],z:[-2,2],rx:[-360,360],ry:[-360,360],rz:[-360,360],sx:[.01,3],sy:[.01,3],sz:[.01,3],rough:[0,1],metal:[0,1],glow:[0,2],taper:[-1.8,1.8],twist:[-360,360],bevel:[0,.49]};
        if(!Object.hasOwn(bounds,a.field)||!Number.isFinite(n)||n<bounds[a.field][0]||n>bounds[a.field][1])throw Error('Invalid part control or value.');
        remember();obj[a.field]=n;
        if(obj.keys?.length)recordKey(obj,objectKeys,nowIn(chosen()),[a.field]);
      }
      refresh();break;
    }
    case 'keyframe':{
      const c=chosen();if(!c||!liveModel(c))throw Error('Select a 3D shot.');
      const obj=activeObject(c);remember();recordKey(obj||c,obj?objectKeys:cameraKeys,nowIn(c));refresh();break;
    }
    case 'select':if(!Number.isInteger(n)||!project.clips[n])throw Error('Shot does not exist.');choose(n);break;
    case 'seek':if(typeof n!=='number'||n<0||n>total())throw Error('Seek outside cut.');pause();seek(n);break;
    case 'split':case 'trimL':case 'trimR':case 'earlier':case 'later':case 'remove':{
      const prev=JSON.stringify(project.clips);change(a.op);if(JSON.stringify(project.clips)===prev)throw Error('Edit did not change the selection.');break;
    }
    case 'undo':if(!historyBack.length)throw Error('No edit to undo.');restore(historyBack,historyNext);break;
    case 'format':if(!['16:9','9:16','4:5','1:1'].includes(n))throw Error('Unsupported format.');
      remember();project.format=n;refresh();break;
    case 'set':{
      if(['expression3d','action','emotion','dialogue','fov'].includes(a.field)){
        const sh=project.film?.shots.find(s=>s.id===chosen()?.shot);
        const actor=sh?.people?.[0],line=sh?.dialogue?.[0];
        if(!sh)throw Error('Select a 3D shot.');
        if(a.field==='fov'&&sh.camera&&Number.isFinite(n)&&n>=12&&n<=95){remember();sh.camera.fov=n}
        else if(a.field==='expression3d'&&actor&&['neutral','happy','excited','sad','angry','curious','surprised','warm','afraid','focused'].includes(n)){remember();actor.face=n}
        else if(a.field==='action'&&actor&&(actor.seat?['sit','stand','idle']:actor.travel?['walk','run']:['idle','wave','nod','point','jump']).includes(n)){remember();actor.action=n}
        else if(a.field==='emotion'&&line&&['neutral','warm','excited','happy','sad','angry','urgent','calm','afraid','surprised','curious','whisper'].includes(n)){remember();line.emotion=n}
        else if(a.field==='dialogue'&&line&&typeof n==='string'&&n.trim()&&n.length<=500){remember();line.text=n;delete line.spoken}
        else throw Error('Selected shot or value is incompatible with this acting edit.');
        project.needsRender=true;tab='Acting';refresh();$('state').textContent='3D render needed';break;
      }
      const desc=Object.values(controls).flatMap(s=>Object.entries(s)).find(([k])=>k===a.field)?.[1];
      if(!desc||!chosen())throw Error('Select a supported picture, color, sound or title field.');
      const [,type,max]=desc;
      if(typeof type==='number'?typeof n!=='number'||!Number.isFinite(n)||n<type||n>max:
        Array.isArray(type)?!type.includes(n):typeof n!=='string'||n.length>500||type==='color'&&!/^#[\da-f]{6}$/i.test(n))throw Error('Invalid edit value.');
      remember();chosen()[a.field]=n;
      if(chosen().keys?.length&&cameraKeys.includes(a.field))recordKey(chosen(),cameraKeys,nowIn(chosen()),[a.field]);
      refresh();break;
    }
    default:throw Error('Unsupported edit operation.');
  }
  notify('Claude applied '+(a.field||a.op));
  return true;
}
let pendingAck;
async function acknowledge(){
  if(!pendingAck)return;
  await tool('orbit_ack',pendingAck);pendingAck=null;
}
async function syncClaude(){
  if(!hostReady||!session||syncing||busy||running)return;
  syncing=true;
  try{
    await acknowledge();
    const state=await tool('orbit_pull',{session,after:revision});
    for(const entry of state.commands){
      if(entry.id<=revision)continue;
      if(entry.id!==revision+1)throw Error('Missing edits. Reopen the editor.');
      try{
        if(!await applyAction(entry.action))throw Error('Editor busy.');
        revision=entry.id;
      }catch(e){
        clearInterval(pollTimer);
        pendingAck={session,id:entry.id,ok:false,clipId:chosen()?.id||''};await acknowledge();
        throw Error('Edit '+entry.id+' stopped. '+e.message+' Resolve it and choose Activity → Sync Claude edits.');
      }
      pendingAck={session,id:entry.id,ok:true,clipId:chosen()?.id||''};await acknowledge();
    }
    startPolling();
  }finally{syncing=false}
}
async function shareFrame(){
  pause();
  const thumb=el('canvas');thumb.width=384;thumb.height=Math.round(384*canvas.height/canvas.width);
  thumb.getContext('2d').drawImage(canvas,0,0,thumb.width,thumb.height);
  const result={time:fmt(pos),selected,seconds:total(),clips:project.clips.length,checks:checks().slice(0,15)};
  await rpc('ui/update-model-context',{content:[{type:'text',text:JSON.stringify(result)},{type:'image',mimeType:'image/jpeg',data:thumb.toDataURL('image/jpeg',.8).split(',')[1]}]});
  notify('Current frame and review notes shared with the host.');
}
function bytes64(text){
  const raw=atob(text),b=new Uint8Array(raw.length);
  for(let i=0;i<raw.length;i++)b[i]=raw.charCodeAt(i);
  return b;
}
async function openProgram(data,blob){
  if(!blob)return;
  const name=data.name||'First Rain.mp4',a=await loadAsset(name,blob,'video');
  const fps=data.fps||24,shots=data.shots||[{id:name,seconds:a.duration}];
  const ranges=shotRanges(shots,fps,a.duration);
  project.film=data.film?clone(data.film):null;project.fps=data.fps||24;project.format=data.reel?'9:16':'16:9';
  project.clips=shots.map(s=>{
    const {start,end}=ranges.get(s.id);
    const c=blank(name,s.id.charAt(0).toUpperCase()+s.id.slice(1),start,end);
    c.shotStart=start;c.shotEnd=end;
    if(data.layers){c.dialogueGain=100;c.effectsGain=100}
    c.shot=s.id;if(data.reel)c.fit='Fill';
    return c;
  });
  project.needsRender=false;
  selected=Math.min(2,project.clips.length-1);pos=offset(selected)+duration(chosen())*.52;
  refresh();notify('Loaded '+project.clips.length+' shots on the timeline.');
  await thumbnails(a);
}
async function fetchMedia(data){
  const bytes=[];
  for(let offset=0;offset<data.size;offset+=180000){
    const block=await tool('orbit_media',{session,offset,job:data.job||''});
    bytes.push(bytes64(block.data));
  }
  return new Blob(bytes,{type:'video/mp4'});
}
async function renderFromHost(){
  if(!hostReady||busy)return;
  pause();busy=true;
  const btn=$('fields').querySelector('.primary');if(btn)btn.disabled=true;
  const version=JSON.stringify(project);
  try{
    if(project.clips.some(c=>c.liveShot||c.surfaces?.length))throw Error('Switch live shots back to original footage before refreshing.');
    const state=await tool('orbit_preview',{session,film:project.film});
    notify('Rendering the new 3D preview…');
    for(let attempts=0;attempts<600;attempts++){
      await new Promise(r=>setTimeout(r,1500));
      const info=await tool('orbit_progress',{session,job:state.job});
      if(info.error)throw Error(info.error);
      if(info.done){
        if(JSON.stringify(project)!==version)throw Error('The edit changed during rendering. Render again to apply the latest changes.');
        const blob=await fetchMedia(info);
        const a=await loadAsset('Take '+state.job+'.mp4',blob,'video');
        a.generated=true;
        if(JSON.stringify(project)!==version)throw Error('Edit changed while fetching the take. Your edit was kept.');
        const next=retarget(project,info,a);
        remember();project=next;pos=Math.min(total(),pos);refresh();
        thumbnails(a).catch(fail);
        notify('Rendered take loaded. Undo returns to your previous cut.');return;
      }
    }
    throw Error('Preview is taking too long. Use the local film command.');
  }finally{busy=false;if(btn)btn.disabled=false}
}
let pollTimer;
function startPolling(){
  clearInterval(pollTimer);
  pollTimer=setInterval(()=>syncClaude().catch(e=>{clearInterval(pollTimer);fail(e)}),2200);
}
async function connect(){
  window.addEventListener('message',async event=>{
    if(event.source!==window.parent||hostSource&&event.origin!==hostSource)return;
    const msg=event.data;if(!msg||msg.jsonrpc!=='2.0')return;
    if(calls.has(msg.id)&&!msg.method){
      hostSource=event.origin;
      const call=calls.get(msg.id);calls.delete(msg.id);clearTimeout(call.timer);
      if(msg.error)call.reject(Error(msg.error.message));else call.resolve(msg.result);return;
    }
    if(!hostReady)return;
    if(msg.method==='ui/notifications/tool-result'){
      const data=msg.params?.structuredContent;
      if(!data?.session||data.session===session)return;
      session=data.session;revision=0;pendingAck=null;
      try{
        if(data.size&&!dirty){
          const payload=await tool('orbit_project',{session});
          await openProgram({...data,film:payload.film},await fetchMedia(data));
        }
        $('connection').textContent='Claude connected';
        startPolling();
      }catch(e){fail(e)}
    }
    if(msg.method==='ui/resource-teardown'){
      clearInterval(pollTimer);pause();send({id:msg.id,result:{}});
    }
  });
  const host=await rpc('ui/initialize',{appInfo:{name:'Orbit Forge Cut Room',version:'2.0.0'},appCapabilities:{availableDisplayModes:['inline','fullscreen']},protocolVersion:'2026-01-26'});
  hostReady=true;
  send({method:'ui/notifications/initialized',params:{}});
  if(host?.hostCapabilities?.updateModelContext){
    const share=button('Share frame',()=>shareFrame().catch(fail));$('review').before(share);
  }
  if(host?.hostContext?.availableDisplayModes?.includes('fullscreen')){
    $('review').before(button('Expand',()=>rpc('ui/request-display-mode',{mode:'fullscreen'}).catch(fail)));
  }
  send({method:'ui/notifications/size-changed',params:{height:Math.max(700,document.documentElement.scrollHeight)}});
}
async function bootEditor(){
  if(boot.companion){
    refresh();$('empty').textContent='Open '+boot.companion;
    notify('Select the companion .orbit file to edit this film from disk.');return;
  }
  if(boot.reel)project.format='9:16';
  refresh();
  if(boot.media){
    const data=bytes64(boot.media);delete boot.media;
    if(boot.layers)await loadStems(boot.layers);
    await openProgram(boot,new Blob([data],{type:'video/mp4'}));
  }
  if(boot.portrait){
    const model=bytes64(boot.portrait);delete boot.portrait;
    const a=await loadAsset('portrait.glb',new Blob([model],{type:'model/gltf-binary'}),'model');
    appendAsset(a);
    if(boot.voice){
      const wav=bytes64(boot.voice);delete boot.voice;
      appendAsset(await loadAsset('hindi.wav',new Blob([wav],{type:'audio/wav'}),'sound'));
    }
    tab='3D';historyBack.length=0;historyNext.length=0;dirty=false;
    $('state').textContent='Local project';refresh();
    notify('Portrait ready. Play the take or change the expression and lighting.');
  }else if(!boot.shots&&!chosen()&&window.parent!==window)await connect();
  else if(!chosen())notify('Import media to start a new edit.');
}
bootEditor().catch(e=>{if(!chosen())refresh();fail(e)});
