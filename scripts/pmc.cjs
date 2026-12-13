// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
const oneSource=require('./one-source.cjs')
const expected={
  JATS:'a4cbe2c1da006099dfd10ef561f5b0e9c5176b0430759ad0a035dcc67556fa0d',
  PDF:'c971e6740109ae7a88923d332c6b77d50d4d8904a243c3e0f9fdb5d3a6a6d5e3'
}
module.exports=async function archive(page,click,fallback){
  await page.setViewportSize({width:320,height:810})
  const panel=page.locator('#panel'),reader=page.locator('#reader'),coverage=page.locator('#coverage')
  const within=async node=>assert.ok(await node.evaluate(e=>e.scrollWidth<=e.clientWidth),'horizontal overflow')
  const previewed=()=>panel.getByText('Approved order for this preview').waitFor()
  const confirm=async()=>{
    await previewed()
    await click('Run simulation')
    await page.locator('#modal').waitFor({state:'hidden',timeout:30000})
  }
  const inspect=async(format,provider)=>{
    await previewed()
    const scope=panel.locator('.copy-review')
    const text=await scope.innerText()
    for(const s of [format+' · PMC100.2',expected[format],'10.0000/plot-a','A. Example','CC0-1.0',format==='PDF'?'2498 bytes':'1365 bytes'])assert.ok(text.includes(s),s)
    assert.equal(await scope.locator('a,iframe,embed,img').count(),0)
    if(provider==='pmc_cloud'){
      assert.match(text,/Cloud gap · verify JATS separately/)
    }else{
      assert.ok(text.includes('Selected in '+provider))
      assert.ok(text.includes('Source status · '))
    }
    const routes=await panel.textContent()
    assert.ok(!routes.includes('api.openalex.org')&&!routes.includes('api.crossref.org'))
    assert.equal(routes.includes('pmc_id · resolve'),provider==='crossref')
    await within(scope)
    await within(page.locator('#modal'))
    await confirm()
    await reader.getByText('Archive edition · PMC100.2',{exact:true}).waitFor()
    assert.equal(await page.evaluate(()=>document.activeElement.id),'reader')
    await reader.getByText('Archive edition · PMC100.2',{exact:true}).press('Enter')
    const file=reader.locator('.archive-facts')
    const facts=await file.innerText()
    assert.ok(facts.includes('File SHA-256 · '+expected[format]))
    assert.match(facts,/Text SHA-256 · [a-f0-9]{64}/)
    assert.match(facts,/PMID · 31001 · Journal version/)
    assert.doesNotMatch(facts,/unspecified|undefined/)
    await reader.getByText('Passage candidate',{exact:true}).waitFor()
    assert.equal(await reader.locator('mark').textContent(),'[ Shade reduced noon canopy temperature by 2 C in plot A. ]')
    if(format==='PDF'){
      assert.match(facts,/Archive retraction flag · false/)
      await reader.getByText(/Results ¶\d+ · page 4 · bytes/).waitFor()
      await reader.getByText('Printed 3 · original SHA-256').waitFor()
      await page.waitForFunction(()=>document.querySelector('#reader canvas')?.width>1000)
    }else{
      assert.match(facts,/Archive datestamp · 2026-12-08 · Publication · 2025-12-09/)
      await reader.getByText(/Results ¶\d+ · page 1 · bytes \[8, 63\)/).waitFor()
    }
    await within(reader)
    await within(coverage)
  }
  if(fallback){
    await oneSource(page,click,'pmc_cloud')
    await panel.getByText('Simulation options',{exact:true}).click()
    await panel.getByLabel('Simulate an outage').selectOption('pmc_cloud')
    await click('Preview selected routes')
    assert.equal(await panel.locator('.copy-review').count(),0)
    await confirm()
    const gap=coverage.locator('summary').filter({hasText:'Partial coverage'})
    await gap.first().waitFor()
    await click('Preview JATS alternative')
    await inspect('JATS','pmc_cloud')
    await gap.first().waitFor()
    assert.equal(await coverage.getByText('Preview JATS alternative').count(),0)
    await click('New question')
    await oneSource(page,click,'pmc_id')
    await panel.getByLabel('PMC identifier').selectOption('mid')
    const cloud=panel.getByLabel('pmc_cloud',{exact:true})
    await cloud.check()
    await click('Preview selected routes')
    await page.getByText(/This example manuscript has no approved copy/).waitFor()
    await cloud.uncheck()
    await click('Preview selected routes')
    await previewed()
    assert.match(await panel.textContent(),/NIHMS100/)
    assert.equal(await panel.locator('.copy-review').count(),0)
    await confirm()
    await page.getByText('Identifier check only',{exact:true}).waitFor()
    assert.match(await coverage.innerText(),/Archive check · PMC100\.1/)
    assert.match(await coverage.innerText(),/manuscript · no file/)
    assert.equal(await reader.locator('mark').count(),0)
    await within(coverage)
    console.log('Cloud gap retained after a separate JATS preview. Manuscript remained an identifier only.')
    return
  }
  for(const [provider,format] of [['openalex','JATS'],['crossref','PDF']]){
    if(provider==='crossref')await click('New question')
    await oneSource(page,click,provider)
    await panel.getByLabel('Academic lookup',{exact:true}).selectOption('doi')
    await click('Preview selected routes')
    await confirm()
    const start=await page.locator('#runs').inputValue()
    const entry=reader.getByText('Inspect a permitted copy',{exact:true})
    await entry.press('Enter')
    await reader.getByRole('button',{name:'Preview '+format+' copy'}).press('Enter')
    await inspect(format,provider)
    assert.notEqual(await page.locator('#runs').inputValue(),start)
    await click('Back to earlier snapshot')
    await entry.waitFor()
    assert.equal(await page.locator('#runs').inputValue(),start)
    assert.equal(await reader.locator('mark').count(),0)
  }
  console.log('OpenAlex to JATS and Crossref to PDF · versioned hashes, returned snapshots and physical page 4 at 320 px')
}
