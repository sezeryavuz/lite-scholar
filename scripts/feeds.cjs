// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
module.exports=async function feeds(page,click){
  const panel=page.locator('#panel'),reader=page.locator('#reader')
  await page.setViewportSize({width:320,height:820})
  await require('./one-source.cjs')(page,click,'w3c',false)
  for(const id of ['trt','mit'])await panel.getByLabel(id,{exact:true}).check()
  await click('Preview selected routes')
  await panel.getByText('Approved order for this preview').waitFor()
  const preview=await panel.textContent()
  assert.equal(preview.match(/One fixed URL/g)?.length,3)
  assert.match(preview,/bilim_teknoloji_articles\.rss/)
  await click('Run simulation')
  await page.locator('#modal').waitFor({state:'hidden',timeout:12000})
  for(const [title,terms] of [
    ['Gölgeleme ve öğle sıcaklığı',['Science and technology news · RSS · tr','2026-12-10T09:00:00Z','reported as Thu, 10 Dec 2026 12:00:00 +0300','Modified · unknown']],
    ['Canopy shade trial and noon temperatures',['Institutional research news · RSS · en','04:00:00 EST','Paper mentioned · 10.0000/plot-a','separate source']],
    ['Shade sensor vocabulary',['Standards announcement · Atom · en','Announced document · Working Draft · 2026-12-07','Published · 2026-12-10','Current status and effective dates remain unverified.']]
  ]){
    await page.locator('#list').getByText(title,{exact:true}).click()
    await reader.getByText('Feed entry',{exact:true}).click()
    const section=reader.locator('details').filter({hasText:'Feed entry'})
    const text=await section.innerText()
    for(const value of [...terms,'First seen here','Captured','Local title match','Entry digest'])assert.ok(text.includes(value),value)
    assert.match(text,/[a-f0-9]{64}/)
    assert.equal(await section.locator('a,img,iframe').count(),0)
    assert.equal(await reader.evaluate(e=>e.scrollWidth<=e.clientWidth),true)
  }
  console.log('Three feed readers · original dates, Turkish text, a related DOI and a dated draft passed at 320 px')
}
