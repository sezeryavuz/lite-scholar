// SPDX-License-Identifier: Apache-2.0
// Start from the closed discovery picker on a fresh question.
const assert=require('node:assert/strict')
module.exports=async function oneSource(page,click,source,bothLanguages){
  await click('Simulate discovery')
  const panel=page.locator('#panel')
  await panel.getByText('Additional source fixtures').waitFor()
  const selected=panel.locator('input[type=checkbox]:checked')
  while(await selected.count())await selected.first().uncheck()
  await panel.getByText('Additional source fixtures').click()
  await panel.getByLabel(source,{exact:true}).check()
  assert.equal(await selected.count(),1)
  if(bothLanguages){
    await panel.getByText('Simulation options',{exact:true}).click()
    await panel.getByLabel('Review English and Turkish variants').check()
  }
}
