// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
module.exports=async function national(page,click){
  const panel=page.locator('#panel'),reader=page.locator('#reader')
  const article=page.locator('#list').getByText('Gölge altında yaprak sıcaklığı')
  await page.setViewportSize({width:360,height:800})
  for(const refresh of [false,true]){
    await click('Simulate discovery')
    await panel.getByText('Additional source fixtures').waitFor()
    if(!refresh){
      const selected=panel.locator('input[type=checkbox]:checked')
      while(await selected.count())await selected.first().uncheck()
      await panel.getByText('Additional source fixtures').click()
      await page.getByLabel('trdizin',{exact:true}).check()
      await panel.getByText('Simulation options',{exact:true}).click()
      await page.getByLabel('Review English and Turkish variants').check()
    }
    await click('Preview selected routes')
    await panel.getByText('Approved order for this preview').waitFor()
    const preview=await panel.textContent()
    assert.match(preview,/Year precision · publication years 2024 to 2026/)
    assert.match(preview,/gölge yaprak sıcaklığı/)
    assert.match(preview,/shade leaf temperature/)
    assert.equal(preview.includes('Recheck the original article by DOI'),refresh)
    assert.doesNotMatch(preview,/Day precision/)
    await click('Run simulation')
    await page.locator('#modal').waitFor({state:'hidden',timeout:30000})
    await article.waitFor()
    assert.equal(await page.locator('#list [data-edition]').count(),refresh?2:1)
    await article.click()
    await reader.getByText(refresh?/Current · retracted/:/Current · unchecked/).waitFor()
    assert.match(await reader.innerText(),/TR Dizin · 61 · Leaf temperature in shade/)
    await reader.getByText(/Why here/).click()
    await reader.locator('summary').filter({hasText:/sıcaklığı · tr · rank/}).click()
    assert.match(await reader.innerText(),/publication year · year/)
    assert.match(await reader.innerText(),/\/items\/year/)
    assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=360))
    if(refresh){
      await page.locator('#list').getByText(/Düzeltme · ölçüm saati/).click()
      await reader.getByText(/Current · unchecked/).waitFor()
      assert.match(await reader.innerText(),/notice\s+\/\s+edition/i)
    }
  }
  console.log('TR Dizin year precision, multilingual lookup, DOI recheck and distinct correction passed at 360 px')
}
