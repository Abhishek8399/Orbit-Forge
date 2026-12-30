// Isolated host emulator, not a Claude account. A browser iframe exchanges
// MCP Apps messages with the actual compiled stdio server.
const {spawn}=require('node:child_process');
const {createInterface}=require('node:readline');
const {chromium}=require('playwright');
const assert=require('node:assert/strict');
const exe=process.argv[2]||'bin/forge2.exe';
const cli=spawn(exe,['mcp'],{stdio:['pipe','pipe','inherit'],windowsHide:true});
let id=0;
const waiting=new Map();
createInterface({input:cli.stdout}).on('line',line=>{
  const data=JSON.parse(line);
  const cb=waiting.get(data.id);if(cb)cb(data);
  waiting.delete(data.id);
});
function rpc(method,params={}){
  const n=++id;
  return new Promise(resolve=>{
    waiting.set(n,resolve);
    cli.stdin.write(JSON.stringify({jsonrpc:'2.0',id:n,method,params})+'\n');
  });
}
async function tool(name,args={}){
  const result=(await rpc('tools/call',{name,arguments:args})).result;
  assert.equal(result.isError,undefined,result.content[0].text);
  return result;
}
(async()=>{
 const init=(await rpc('initialize',{protocolVersion:'2025-11-25',capabilities:{},clientInfo:{name:'test',version:'1'}})).result;
 assert.equal(init.serverInfo.name,'orbit-forge');
 const tools=(await rpc('tools/list')).result.tools;
 const uri=tools.find(t=>t.name==='open_editor')._meta.ui.resourceUri;
 const data=(await rpc('resources/read',{uri})).result.contents[0];
 assert.equal(data.mimeType,'text/html;profile=mcp-app');
 const open=await tool('open_editor'),session=open.structuredContent.session;
 const browser=await chromium.launch({channel:'msedge',headless:true});
 try{
  const page=await browser.newPage({viewport:{width:1280,height:840}});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.exposeFunction('relay',async(method,params)=>(await rpc(method,params)).result);
  await page.route('https://orbit-host.test/**',route=>route.fulfill({contentType:'text/html',body:'<!doctype html><iframe title="Editor" style="width:100%;height:810px;border:0" sandbox="allow-scripts allow-downloads"></iframe>'}));
  await page.goto('https://orbit-host.test/');
  await page.evaluate(({text,open})=>{
    const child=document.querySelector('iframe');
    window.addEventListener('message',async e=>{
      const message=e.data;
      if(message.method==='ui/notifications/initialized'){
        child.contentWindow.postMessage({jsonrpc:'2.0',method:'ui/notifications/tool-result',params:open},'*');return;
      }
      if(!message.id)return;
      const result=message.method==='ui/initialize'?{protocolVersion:'2026-01-26',hostCapabilities:{serverTools:{}},hostContext:{theme:'dark'},hostInfo:{name:'test',version:'1'}}:await window.relay(message.method,message.params);
      child.contentWindow.postMessage({jsonrpc:'2.0',id:message.id,result},'*');
    });
    child.srcdoc=text;
  },{text:data.text,open});
  const app=page.frameLocator('iframe');
  await app.getByText('Claude connected',{exact:true}).waitFor({timeout:20000});
  assert.equal(await app.locator('#strip button').count(),5);
  for(const command of [{op:'select',value:1},{op:'set',field:'caption',value:'पहली बारिश'},{op:'set',field:'brightness',value:112},{op:'format',value:'16:9'}])await tool('orbit_edit',{session,...command});
  await app.getByText(/Claude applied format/).waitFor({timeout:12000});
  assert.equal(await app.locator('#format').inputValue(),'16:9');
  await app.locator('nav').getByText('Title',{exact:true}).click();
  assert.equal(await app.locator('textarea').inputValue(),'पहली बारिश');
  await app.locator('nav').getByText('Activity',{exact:true}).click();
  await page.screenshot({path:'out/bridge.png'});
  for(const change of [{op:'newScene'},{op:'addShape',value:'Sphere'},{op:'setPart',field:'x',value:.25},{op:'keyframe'}])
    await tool('orbit_edit',{session,...change});
  await app.getByText(/Claude applied keyframe/).waitFor({timeout:18000});
  let state;
  for(let i=0;i<40;i++){
    state=(await tool('orbit_status',{session})).structuredContent;
    if(state.applied===8)break;
    await page.waitForTimeout(100);
  }
  assert.equal(state.applied,8);assert.equal(state.blocked,0);assert.ok(state.clipId);
  assert.equal(await app.locator('.treeNode').count(),5);
  assert.equal(await app.locator('.diamond').count(),1);
  assert.equal(await app.locator('input[name=x]').inputValue(),'0.25');
  const preview=await tool('orbit_preview',{session,film:{version:2,width:256,height:144,fps:24,detail:12,shots:[{id:'sphere',seconds:.25,objects:[{shape:'sphere',mat:'amber'}]}]}});
  let done;
  for(let i=0;i<50;i++){
    await new Promise(r=>setTimeout(r,500));
    done=(await tool('orbit_progress',{session,job:preview.structuredContent.job})).structuredContent;
    if(done.done)break;
  }
  assert.ok(done.done&&done.size>1000,JSON.stringify(done));
  const media=await tool('orbit_media',{session,job:done.job,offset:0});
  assert.equal(Buffer.from(media.structuredContent.data,'base64').toString('ascii',4,8),'ftyp');
  assert.deepEqual(errors,[]);
  console.log('MCP handshake, sandboxed view, five-shot media, eight edits including a native 3D part and key, and GPU preview passed',done.size);
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1}).finally(()=>cli.stdin.end());
