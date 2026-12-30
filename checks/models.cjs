const {chromium}=require('playwright');
const path=require('node:path');
const {pathToFileURL}=require('node:url');
const assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({channel:'msedge',headless:true});
 try{
  const page=await browser.newPage({viewport:{width:1440,height:900}});
  const errors=[];
  page.on('pageerror',e=>{console.log(e.message.slice(0,240));errors.push(e.message)});
  page.on('console',m=>{if(['error','warning'].includes(m.type()))console.log(m.type(),m.text().slice(0,170))});
  await page.goto(pathToFileURL(path.resolve(process.argv[2])).href);
  const input=page.locator('#files');
  await page.waitForTimeout(800);
  for(const file of process.argv.slice(3)){
   await input.setInputFiles(file);
   await page.waitForFunction(()=>document.querySelector('#notice').textContent.startsWith('Added ')||document.querySelector('#notice').style.color!=='',null,{timeout:60000});
   console.log('import',await page.locator('#notice').innerText(),(await page.locator('#fields').innerText()).slice(0,125));
   await page.waitForTimeout(500);
   const basename=path.basename(file,'.glb');
   await page.screenshot({path:'out/ui-'+basename+'.png'});
   await page.locator('select[name=expression]').selectOption('Smile',{timeout:3000});
   await page.locator('input[name=yaw]').press('ArrowRight');
   await page.screenshot({path:'out/ui-'+basename+'-smile.png'});
   if(basename==='portrait'){
    await input.setInputFiles('out/hindi-01.wav');await page.waitForTimeout(600);
    await page.locator('#play').click();await page.waitForTimeout(830);await page.locator('#play').click();
    await page.screenshot({path:'out/ui-speaking.png'});
   }
  }
  assert.deepEqual(errors,[]);
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
