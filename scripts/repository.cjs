// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
module.exports=async function repository(page,click){
  const panel=page.locator('#panel'),reader=page.locator('#reader')
  await page.setViewportSize({width:320,height:820})
  const preview=async mode=>{
    await require('./one-source.cjs')(page,click,'oai_demo',false)
    await panel.getByLabel('Repository collection').selectOption(mode)
    if(!mode){
      await panel.getByText('Simulation options',{exact:true}).click()
      await panel.getByLabel('Follow a second page of results').check()
    }
    await click('Preview selected routes')
    await panel.getByText('Approved order for this preview').waitFor()
    const text=await panel.textContent()
    for(const term of ['Identify','ListSets','Only the Canopy observations set is eligible.'])assert.ok(text.includes(term),term)
    return text
  }
  const single=await preview('record')
  assert.match(single,/GetRecord/)
  assert.match(single,/oai:archive\.example\.org:701/)
  assert.doesNotMatch(single,/ListRecords/)
  await page.keyboard.press('Escape')
  const harvest=await preview('')
  for(const value of ['ListRecords','field:canopy','2026-12-01','2026-12-10','Match titles and subjects locally.'])assert.ok(harvest.includes(value),value)
  await click('Run simulation')
  await page.locator('#modal').waitFor({state:'hidden',timeout:33000})
  await page.locator('#coverage summary').first().click()
  const coverage=await page.locator('#coverage').innerText()
  for(const text of ['1 omitted locally','datestamp through 2026-12-10','resumptionToken=field%2B2%2F'])assert.ok(coverage.includes(text),text)
  for(const [id,basis,day] of [['701','en · local title','01'],['702','tr · local subject','10']]){
    await page.locator('#list').getByText('Example Field Institute · record '+id,{exact:true}).click()
    await reader.getByText('Catalog entry',{exact:true}).click()
    const entry=reader.locator('details').filter({hasText:'Catalog entry'})
    const text=await entry.innerText()
    for(const term of [basis+' match','Reported date · 2024-03','Record datestamp · 2026-12-'+day,'Deletion policy · persistent','Reported DOI · 10.0000/field-'+id,'No abstract or paper saved.'])assert.ok(text.includes(term),term)
    assert.equal(await entry.locator('a,img,iframe').count(),0)
    assert.equal(await reader.evaluate(e=>e.scrollWidth<=e.clientWidth),true)
  }
  assert.doesNotMatch(await page.locator('body').innerText(),/CANARY|Öğle ölçümleri|Shade over orchards|ignored\.pdf/)
  console.log('OAI-PMH · collection check, two pages, record lookup, filtered header and separate catalog dates at 320 px')
}
