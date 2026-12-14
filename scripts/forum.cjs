// SPDX-License-Identifier: Apache-2.0
const assert=require('node:assert/strict')
module.exports=async function forum(page,click){
  const panel=page.locator('#panel'),reader=page.locator('#reader')
  await page.setViewportSize({width:320,height:820})
  for(const [choice,path] of [['','latest.rss'],['category','c/instruments/8.rss'],['tag','tag/temperature.rss'],['topic','t/field-sensors/71.rss']]){
    await require('./one-source.cjs')(page,click,'discourse_demo',false)
    await panel.getByLabel('Discourse example').selectOption(choice)
    await click('Preview selected routes')
    await panel.getByText('Approved order for this preview').waitFor()
    const preview=await panel.textContent()
    assert.ok(preview.includes('https://forum.example.org/'+path),choice)
    assert.ok(preview.includes('No search terms sent.'))
    assert.ok(preview.includes('A missing feed leaves a gap.'))
    if(choice!=='topic')await page.keyboard.press('Escape')
  }
  await click('Run simulation')
  await page.locator('#modal').waitFor({state:'hidden',timeout:12000})
  await page.locator('#list').getByText('Forum · post 980 in topic 71',{exact:true}).click()
  await reader.getByText('Feed entry',{exact:true}).click()
  const entry=reader.locator('details').filter({hasText:'Feed entry'})
  const evidence=await entry.innerText()
  for(const text of ['Public discussion example','forum.example.org · topic 71','Created · 2026-12-09','Latest activity · unknown','Post ID 980 · position 1 in this topic','No participant names or post text saved.'])assert.ok(evidence.includes(text),text)
  assert.equal(await entry.locator('a,img,iframe').count(),0)
  assert.doesNotMatch(await page.locator('body').innerText(),/CANARY|Shade probe thread/)
  assert.equal(await reader.evaluate(e=>e.scrollWidth<=e.clientWidth),true)
  console.log('Fictional forum · four feed paths and one discussion reader passed at 320 px')
}
