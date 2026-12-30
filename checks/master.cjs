// Run from an output folder with out/ available. Usage: node checks/master.cjs path/to/orbitforge.exe
const {chromium}=require('playwright');
const {spawn}=require('node:child_process');
const path=require('node:path'),assert=require('node:assert/strict');
(async()=>{
 const server=spawn(path.resolve(process.argv[2]),['studio','-no-open'],{windowsHide:true});
 let browser;
 try{
  const base=await new Promise((resolve,reject)=>{
    let text='';
    server.stdout.on('data',b=>{text+=b;const match=text.match(/http:\/\/127\.0\.0\.1:\d+\//);if(match)resolve(match[0])});
    server.on('error',reject);server.on('exit',code=>reject(Error('Server stopped '+code)));
  });
  browser=await chromium.launch({channel:'msedge',headless:true});
  const page=await browser.newPage({viewport:{width:1440,height:900},acceptDownloads:true});
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  const click=selector=>page.locator(selector).click();
  await page.goto(base,{timeout:90000});await page.getByText(/Portrait ready/).waitFor({timeout:90000});
  await page.locator('#format').selectOption('16:9');
  await page.locator('#strip button').first().click();
  await page.locator('nav').getByText('Picture',{exact:true}).click();
  await page.waitForFunction(()=>library.get(chosen().name).el.readyState>=2);
  await page.screenshot({path:'out/wide-ui.png'});
  const start=async edge=>{
    await click('#export');await page.locator('#quality').selectOption(String(edge));
    await page.getByRole('button',{name:'Render master',exact:true}).click();
  };
  await start(1280);await page.getByText('Cancel render',{exact:true}).click();
  await page.getByText(/Render canceled/).waitFor();
  for(const [edge,count] of [[1920,24],[3840,4]]){
    await page.evaluate(n=>{
      const c=project.clips[0];c.in=.5;c.out=c.in+n/project.fps;
      project.clips=[c];selected=pos=0;refresh();
    },count);
    const requests=[];
    const check=r=>{if(r.url().endsWith('/master/frame'))requests.push(Number(r.headers()['x-orbit-frame']))};
    page.on('request',check);
    const event=page.waitForEvent('download',{timeout:90000});
    await start(edge);
    const finish=page.waitForFunction(()=>!busy&&!document.querySelector('dialog').open,{},{timeout:90000});
    await finish;
    const status=await page.locator('#notice').textContent();
    assert.match(status,new RegExp('Master ready .*'+count+' frames'),status);
    const dl=await event;
    await dl.saveAs('out/master-'+edge+'.mp4');
    page.off('request',check);
    assert.deepEqual(requests,Array.from({length:count},(_,i)=>i));
    assert.deepEqual(await page.evaluate(()=>[canvas.width,canvas.height,pos,busy]),[1920,1080,0,false]);
    console.log(status);
  }
  assert.deepEqual(errors,[]);
 }finally{if(browser)await browser.close();server.kill()}
})().catch(e=>{console.error(e);process.exitCode=1});
