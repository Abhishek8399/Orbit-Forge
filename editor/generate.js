// Local Lightricks takes are editable media. The original clip and rig survive.
const ltxDraft={prompt:'',seed:42,frames:49,offload:'cpu',pipeline:'fast'};
async function ltxRequest(action,body,signal){
  const response=await fetch('/ltx/'+action,{method:'POST',signal,
    headers:{'Content-Type':'application/json','X-Orbit-Request':'ltx'},body:JSON.stringify(body)});
  if(!response.ok)throw Error(await response.text());
  return response;
}
function generationDialog(){
  if(busy)return;
  const local=location.hostname==='127.0.0.1'&&location.protocol==='http:';
  const status=el('p',local?'Checking local model files…':'Open Studio with the Windows launcher to use the optional local video model.');
  status.setAttribute('role','status');
  const prompt=el('textarea');prompt.ariaLabel='Video prompt';prompt.maxLength=1600;prompt.rows=4;
  prompt.placeholder='A balloon rises over a sunlit harbor. The camera glides forward…';
  prompt.value=ltxDraft.prompt;prompt.oninput=()=>ltxDraft.prompt=prompt.value;
  const grid=el('div',undefined,'generateOptions');
  function select(name,entries,value){
    const label=el('label',name),input=el('select');input.ariaLabel=name;
    for(const [id,title] of entries)input.append(new Option(title,id));
    input.value=String(value);label.append(input);grid.append(label);return input;
  }
  const guide=select('Starting point',chosen()?[['frame','Current frame'],['text','Prompt only']]:[['text','Prompt only']],chosen()?'frame':'text');
  const shape=select('Dimensions',[['1024x576','1024 × 576'],['576x1024','576 × 1024'],['768x768','768 × 768'],['1920x1088','1920 × 1088'],['1088x1920','1088 × 1920']],project.format==='9:16'?'576x1024':project.format==='1:1'?'768x768':'1024x576');
  const pipeline=select('Pipeline',[['fast','Distilled'],['detail','DFR · Detail']],ltxDraft.pipeline);
  const count=select('Length at 24 fps',[[49,'49 frames · 2.04 s'],[97,'97 frames · 4.04 s'],[121,'121 frames · 5.04 s'],[193,'193 frames · 8.04 s']],ltxDraft.frames);
  const mode=select('Offload weights',[['cpu','System RAM'],['disk','Disk'],['none','GPU only']],ltxDraft.offload);
  const seed=el('input');seed.type='number';seed.min=0;seed.max=2147483647;seed.step=1;seed.value=ltxDraft.seed;
  const label=el('label','Seed');label.append(seed);grid.append(label);
  let controller;
  const cancel=button('Cancel generation',()=>controller?.abort());cancel.hidden=true;
  const create=button('Generate and append',async()=>{
    if(busy)return;
    if(!prompt.value.trim()){prompt.focus();status.textContent='Describe a scene first.';return}
    if(!seed.value||!seed.checkValidity()){seed.focus();status.textContent='Use a whole seed from 0 to 2147483647.';return}
    Object.assign(ltxDraft,{frames:+count.value,seed:+seed.value,pipeline:pipeline.value,offload:mode.value});
    const [width,height]=shape.value.split('x').map(Number);
    const job={...ltxDraft,width,height};
    controller=new AbortController();
    busy=true;create.disabled=true;cancel.hidden=false;$('close').disabled=true;prompt.disabled=true;grid.inert=true;
    status.textContent='Generating locally. Keep this window open. Time depends on the GPU, model and frame count.';
    try{
      if(guide.value==='frame'){
        if(!chosen()||deliveryErrors().length)throw Error('Resolve media and render warnings before using a frame.');
        await frameReady(locate(pos));paint();
        job.image=canvas.toDataURL('image/png').split(',')[1];
      }
      const result=await ltxRequest('generate',job,controller.signal);
      const name='Take LTX-'+crypto.randomUUID()+'.mp4';
      const take=await loadAsset(name,await result.blob(),'video');take.generated=true;
      $('window').close();appendAsset(take);notify('LTX take added. The original shot is unchanged. Collect the project to keep the media.');
    }catch(e){
      status.textContent=e.name==='AbortError'?'Generation canceled. The edit is unchanged.':e.message;
    }finally{busy=false;create.disabled=false;cancel.hidden=true;$('close').disabled=false;prompt.disabled=false;grid.inert=false}
  },'primary');
  create.disabled=true;
  modal('Generate video · LTX-2.5',status,prompt,grid,el('p','Produces a video clip with sound. Model weights are optional and separately licensed. No model download starts here.'),create,cancel);
  if(local)ltxRequest('status',{}).then(r=>r.json()).then(info=>{
    if(info.missing.length){
      status.textContent='Local setup required. Follow ltx/README.md in the app folder. Missing files include '+info.missing.slice(0,2).join(', ')+'.';
      return;
    }
    pipeline.options[1].disabled=!info.detail;
    if(!info.detail)pipeline.value='fast';
    status.textContent='Model files found. Hardware capacity is checked by the inference engine.';create.disabled=false;
  }).catch(e=>status.textContent=e.message);
}
on('generate',generationDialog);
