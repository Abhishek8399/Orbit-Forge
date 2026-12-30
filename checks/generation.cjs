// Browser contract test using a rendered local fixture. No LTX weights are assumed.
const {chromium}=require('playwright');
const fs=require('node:fs'),path=require('node:path'),assert=require('node:assert/strict');
(async()=>{
 const browser=await chromium.launch({channel:'msedge',headless:true});
 try{
  const page=await browser.newPage({viewport:{width:1280,height:780}});
  const jobs=[],errors=[];page.on('pageerror',e=>errors.push(e.message));
  const base='http://127.0.0.1:42420/';
  await page.route('**/*',async route=>{
    const r=route.request();
    if(r.url()===base)return route.fulfill({contentType:'text/html',path:path.resolve(process.argv[2])});
    if(!r.url().startsWith(base)||r.method()!=='POST'||r.headers()['x-orbit-request']!=='ltx'){
      errors.push('Unexpected request');return route.abort();
    }
    if(r.url()===base+'ltx/status')return route.fulfill({json:{missing:[],detail:true}});
    if(r.url()===base+'ltx/generate'){
      jobs.push(r.postDataJSON());return route.fulfill({contentType:'video/mp4',path:path.resolve(process.argv[3])});
    }
    return route.abort();
  });
  await page.goto(base);
  for(const n of [1,2]){
    await page.locator('#generate').click();
    await page.getByLabel('Video prompt').fill('A boat on sunlit water');
    if(n===2)await page.getByLabel('Pipeline').selectOption('detail');
    await page.getByRole('button',{name:'Generate and append'}).click();
    await page.waitForFunction(n=>project.clips.length===n,n);
    assert.ok(await page.evaluate(()=>library.get(chosen().name).generated));
  }
  assert.equal(jobs.length,2);assert.equal(jobs[0].pipeline,'fast');assert.equal(jobs[0].image,undefined);
  assert.equal(jobs[1].pipeline,'detail');assert.ok(jobs[1].image.startsWith('iVBOR'));
  const event=page.waitForEvent('download');await page.locator('#save').click();
  const edit=JSON.parse(fs.readFileSync(await (await event).path(),'utf8'));
  assert.equal(edit.media.length,2);
  assert.ok(await page.evaluate(async()=>{
    const b=new Blob(['abcd']),wrong=new Blob(['ABCD']);
    try{await verifyMedia([{name:'clip',size:b.size,hash:await mediaHash(b)}],'clip',wrong)}
    catch(e){return e.message.includes('Different content')}
    return false;
  }));
  await page.locator('#undo').click();assert.equal(await page.locator('#strip button').count(),1);
  assert.deepEqual(errors,[]);console.log('Fixture-backed LTX controls, prompt and frame requests, MP4 insertion, embedding, same-size media substitution and undo passed.');
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1});
