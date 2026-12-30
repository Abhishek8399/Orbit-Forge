// Sample the real editor timeline at exact frame boundaries. Useful for
// GPU regression testing without relying on a real-time screen recording.
const {chromium}=require('playwright');
const {pathToFileURL}=require('node:url');
const fs=require('node:fs');
const path=require('node:path');
const assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({channel:'msedge',headless:true});
 try{
  const page=await browser.newPage({viewport:{width:1440,height:900}});
  const destination=path.resolve(process.argv[3]);
  fs.mkdirSync(destination);
  const errors=[];page.on('pageerror',e=>errors.push(e.message));
  await page.goto(pathToFileURL(path.resolve(process.argv[2])).href);
  const input=page.locator('#files');
  await page.locator('#format').selectOption('9:16');
  await input.setInputFiles('out/portrait.glb');
  await page.locator('select[name=expression]').waitFor({timeout:60000});
  await input.setInputFiles('out/hindi-01.wav');
  await page.locator('select[name=track]').waitFor();
  await page.waitForTimeout(900);
  await page.locator('nav').getByText('3D',{exact:true}).click();
  await page.screenshot({path:'out/portrait-editor.png'});
  const seconds=Number(await page.locator('#scrub').getAttribute('max'));
  assert.ok(seconds>4&&seconds<4.3);
  for(let i=0;i<Math.ceil(seconds*24);i++){
    const body=await page.locator('#scrub').evaluate((control,t)=>{
      control.value=t;control.dispatchEvent(new Event('input',{bubbles:true}));
      return document.querySelector('#picture canvas').toDataURL('image/png').split(',')[1];
    },i/24);
    fs.writeFileSync(path.join(destination,'frame-'+String(i).padStart(6,'0')+'.png'),Buffer.from(body,'base64'),{flag:'wx'});
    if(i%20===0)console.log('Sampled',i);
  }
  assert.deepEqual(errors,[]);
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
