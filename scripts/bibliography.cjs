// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
const {createHash}=require('node:crypto')
const fs=require('node:fs')
const {execFileSync}=require('node:child_process')

module.exports=async function bibliography(page,click,origin,shot){
  const panel=page.locator('#panel')
  const modal=page.locator('#modal')
  const save=panel.getByRole('button',{name:'Confirm and save ZIP'})
  const check=panel.getByRole('checkbox')
  const route=new RegExp('/v1/exports/export_[a-f0-9-]+$')
  const confirm=new RegExp('/v1/exports/export_[a-f0-9-]+/confirm$')
  const sha=data=>createHash('sha256').update(data).digest('hex')
  let downloads=0,reads=0,dispatches=0
  page.on('download',()=>downloads++)
  page.on('request',r=>{
    if(route.test(r.url())&&r.method()==='GET')reads++
    if(/\/(simulations|provider-bindings|provider-test)/.test(r.url()))dispatches++
  })
  const fits=async()=>assert.ok(await modal.evaluate(el=>el.scrollWidth<=el.clientWidth&&document.documentElement.scrollWidth<=innerWidth))
  const preview=async(format,audience,capture=false)=>{
    await click('Export')
    await panel.getByLabel('Bibliography format').selectOption(format)
    await panel.getByLabel('Archive audience').selectOption(audience)
    const response=page.waitForResponse(r=>r.url()===origin+'/v1/exports'&&r.request().method()==='POST')
    await click('Preview ZIP')
    const item=await(await response).json()
    await save.waitFor()
    assert.ok(await save.isDisabled())
    assert.equal(item.bibliography.count,10)
    assert.equal(item.bibliography.coverage_complete,false)
    assert.equal(await panel.locator('h2').evaluate(e=>document.activeElement===e),true)
    await panel.getByText(/^Partial coverage/).waitFor()
    const changes=panel.getByRole('region',{name:'Field changes by record number'})
    assert.ok((await changes.textContent()).includes('Records 8–9 · URL'))
    if(capture)await shot('archive-'+format+'-'+item.request.audience)
    await changes.focus()
    await page.keyboard.press('End')
    await fits()
    await panel.locator('summary').click()
    await panel.getByText(item.digest,{exact:true}).waitFor()
    await fits()
    await check.focus()
    await page.keyboard.press('Space')
    await page.keyboard.press('Tab')
    assert.ok(await save.isEnabled())
    assert.equal(await save.evaluate(e=>document.activeElement===e),true)
    return item
  }
  await click('Open synthetic study')
  await page.locator('#reader mark').waitFor()
  for(const [format,audience,width] of [['BibTeX','Private local study',1300],['RIS','Redacted handoff',320],['CSL-JSON','Private local study',320]]){
    await page.setViewportSize({width,height:810})
    await page.emulateMedia({colorScheme:width===320?'dark':'light'})
    const x=await preview(format,audience,true)
    const saved=page.waitForEvent('download')
    await page.keyboard.press('Enter')
    const download=await saved
    assert.equal(download.suggestedFilename(),'study.zip')
    const file=await download.path()
    const data=fs.readFileSync(file)
    assert.equal(sha(data),x.digest)
    assert.equal(data.byteLength,x.bibliography.archive_bytes)
    const verification=JSON.parse(execFileSync('bin/lite-scholar',['verify','--digest',x.digest],
      {input:data,stdio:['pipe','pipe','pipe']}))
    assert.equal(verification.sha256,x.digest)
    assert.equal(verification.export_sha256,x.bibliography.export_sha256)
    assert.equal(verification.format,x.bibliography.format)
    assert.equal(verification.matched_external_digest,true)
    assert.equal(verification.coverage_complete,false)
    assert.equal(verification.members,4)
    const evidence=execFileSync('python3',['-B','-c',
      'import sys,zipfile; z=zipfile.ZipFile(sys.argv[1]); assert len(z.namelist())==4 and z.testzip()==None;sys.stdout.buffer.write(z.read("evidence.json"))',file],
      {stdio:['ignore','pipe','pipe']})
    assert.equal(sha(evidence),x.bibliography.export_sha256)
    assert.equal(JSON.parse(evidence).request.audience,x.request.audience)
    if(audience==='Private local study')assert.equal(sha(evidence),'aca75fb754c624d598a29141df093358bd68e079c3cd462552a49b1d855daa14')
    else assert.ok(!data.includes('Does shade reduce'))
    await page.keyboard.press('Escape')
  }

  await preview('RIS','Private local study')
  await page.route(route,async r=>{
    const original=await r.fetch(),bytes=await original.body()
    bytes[1]^=1
    await r.fulfill({response:original,body:bytes})
  },{times:1})
  await page.keyboard.press('Enter')
  await page.locator('#error').getByText(/Archive integrity check failed/).waitFor()
  assert.ok(await save.isDisabled())
  assert.equal(await check.isChecked(),false)
  await page.keyboard.press('Escape')

  await preview('BibTeX','Private local study')
  await page.route(route,r=>r.fulfill({status:403,contentType:'application/json',body:'{}'}),{times:1})
  await page.keyboard.press('Enter')
  await page.locator('#error').getByText(/Download unavailable/).waitFor()
  await page.keyboard.press('Escape')

  await preview('CSL-JSON','Private local study')
  const before=reads
  let dispatch,release
  const started=new Promise(resolve=>{dispatch=resolve})
  const held=new Promise(resolve=>{release=resolve})
  await page.route(confirm,async r=>{
    dispatch()
    await held
    await r.continue()
  },{times:1})
  const settled=page.waitForResponse(r=>confirm.test(r.url()))
  await page.keyboard.press('Enter')
  await started
  await page.keyboard.press('Escape')
  await modal.waitFor({state:'hidden'})
  release()
  await (await settled).finished()
  await page.evaluate(()=>new Promise(resolve=>requestAnimationFrame(()=>requestAnimationFrame(resolve))))
  assert.equal(reads,before)
  assert.equal(downloads,3)
  assert.equal(dispatches,0)
  assert.equal(await modal.isVisible(),false)
  console.log('Three bibliography archives · 320 px and desktop, field changes, audience, digest mismatch, lost access and dismissed confirmation passed')
}
