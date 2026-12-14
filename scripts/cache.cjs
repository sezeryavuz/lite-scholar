// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
module.exports=async function metadata(page,click){
  const settings=async()=>{
    const r=await page.request.get(new URL('/v1/owner/providers',page.url()).href)
    assert.equal(r.status(),200)
    return r.json()
  }
  await page.setViewportSize({width:360,height:790})
  const run=async(refresh=false)=>{
    await click('Simulate discovery')
    if(!refresh){
      for(const name of ['openalex','hn_search','hn_official','mit','trt','nasa','datacite','pmc_cloud']){
        const box=page.getByLabel(name,{exact:true})
        if(await box.isChecked())await box.uncheck()
      }
    }
    await page.getByText('Simulation options',{exact:true}).click()
    const reuse=page.getByLabel(/^Allow temporary reuse/)
    assert.equal(await reuse.isChecked(),false)
    await reuse.check()
    await click('Preview selected routes')
    await page.getByText(/Only complete anonymous OpenAlex/).waitFor()
    await click('Run simulation')
    await page.locator('#modal').waitFor({state:'hidden',timeout:10000})
    await page.locator('#coverage summary').first().waitFor()
    await page.locator('#coverage summary').first().click()
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=360),'cache control overflow')
    return page.locator('#coverage').innerText()
  }
  assert.match(await run(),/cache stored · age 0s/)
  const initial=await settings()
  assert.equal(initial.ledger.used.Attempts,1)
  assert.equal(initial.metadata_cache.crossref.entries,1)
  await click('New question')
  assert.match(await run(),/cache fresh · age/)
  assert.equal((await settings()).ledger.used.Attempts,1)
  const changed=await run(true)
  assert.match(changed,/crossref/)
  const refresh=await settings()
  assert.equal(refresh.ledger.used.Attempts,3)
  await click('New question')
  assert.match(await run(),/cache stored · age 0s/)
  await click('Settings')
  await click('Inspect temporary pages')
  await page.getByText('1 cached page',{exact:true}).waitFor()
  await click('Discard temporary pages')
  await page.getByText('Settings → Providers',{exact:true}).waitFor()
  const cleared=await settings()
  assert.equal(Object.keys(cleared.metadata_cache).length,0)
  assert.equal(cleared.ledger.used.Attempts,4)
  await click('Close')
  assert.ok(await page.locator('#list button').count()>0)
  console.log('Session metadata opt-in, local hit, refresh debit and explicit disposal passed')
}
