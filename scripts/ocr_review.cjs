// SPDX-License-Identifier: Apache-2.0
// An isolated, offline browser with generated pixels. No user files.
const assert = require('node:assert/strict')
const {createHash} = require('node:crypto')
const {execFileSync} = require('node:child_process')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const {pathToFileURL} = require('node:url')
const {chromium} = require('playwright')

const hash = bytes => createHash('sha256').update(bytes).digest('hex')
const url = pathToFileURL(path.resolve('helpers/ocr/review.html')).href
const engine = process.argv.includes('--engine')
const binary = 'bin/lite-scholar'
const command = ['ocr','--page','3','--language','tur','--width','940','--height','144']
const encode = object => JSON.stringify(object,(_,v) => {
  if (!v || typeof v !== 'object' || Array.isArray(v)) return v
  return Object.fromEntries(Object.entries(v).sort(([a],[b]) => a < b ? -1 : a > b ? 1 : 0))
}).replace(/[<>&\u2028\u2029]/g, c => '\\u'+c.charCodeAt(0).toString(16).padStart(4,'0')) + '\n'

function fixture() {
  if (engine) {
    // The caller provides a licensed local font for the optional OCR experiment.
    const raw = execFileSync('python3',['-B','-c', [
      'import os,sys',
      'from PIL import Image,ImageFont,ImageDraw',
      'page=Image.new("L",(940,144),255)',
      'font=ImageFont.truetype(os.environ["TEST_FONT"],44)',
      'ImageDraw.Draw(page).text((25,39),"Gölge altında ısı 2 °C düştü.",fill=0,font=font)',
      'sys.stdout.buffer.write(page.tobytes())'
    ].join('\n')], {stdio:['ignore','pipe','pipe']})
    const json = execFileSync(binary,command,{input:raw,stdio:['pipe','pipe','pipe'],timeout:32000})
    const record = JSON.parse(json)
    const index = record.words.findIndex(v => v.text === '*C')
    assert.ok(index >= 0)
    return {raw,record,index,correction:'Gölge altında ısı 2 °C düştü.'}
  }
  // Three original block glyphs. The synthetic machine misreads the unit.
  const raw = Buffer.alloc(216*72,255)
  function draw(x,rows) {
    for (const [y,row] of rows.entries()) {
      for (const [dx,pixel] of Array.from(row).entries()) {
        if (pixel === '#') {
          for (let n=0; n<6; n++) {
            const offset = (12+6*y+n)*216+x+6*dx
            raw.fill(0,offset,offset+6)
          }
        }
      }
    }
  }
  draw(36,['.###.','#...#','....#','...#.','..#..','.#...','#####'])
  draw(92,['.#.','#.#','.#.'])
  draw(116,['.####','#....','#....','#....','#....','#....','.####'])
  const record = {
    engine:'Tesseract 5.5.5',language:'tur',schema:'ocr/2',crop:[0,0,216,72],
    source_sha256:hash(raw),dpi:300,page:3,orientation:0,review:'visual review required',
    quality:'suspect · check signs, units and columns',
    model_sha256:'7393381111e1152420fc4092cb44eef4237580d21b92bf30d7d221aad192c6b7',
    words:[{text:'2',box:[36,12,66,54],confidence:0},{text:'*C',box:[92,12,146,54],confidence:87}]
  }
  record.reading_sha256 = hash(encode(record))
  return {raw,record,index:1,correction:'Ölçüm < 3 & 2 °C'}
}

let stage='start'
async function run() {
  const {raw,record,index,correction} = fixture()
  const browser = await chromium.launch({channel:process.env.CHROME_CHANNEL || 'chrome',
    args:['--disable-background-networking','--disable-sync','--disable-component-update']})
  const directory = fs.mkdtempSync(path.join(os.tmpdir(),'lite-scholar-scan-'))
  try {
    const context = await browser.newContext({offline:true,acceptDownloads:true,viewport:{width:1180,height:820}})
    context.setDefaultTimeout(8000)
    let external = 0, errors = 0, downloads = 0
    context.on('request',req => {if (!req.url().startsWith('file:')) external++})
    context.on('weberror',() => {errors++})
    const page = await context.newPage()
    page.on('download',() => {downloads++})
    await page.goto(url)
    const loc = key => page.locator('#'+key)
    const click = key => loc(key).click()
    const fits = async () => assert.ok(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth))
    const choose = async (source, data) => {
      await loc('scan').setInputFiles({name:'private.gray',mimeType:'application/octet-stream',buffer:source})
      await loc('record').setInputFiles({name:'private.json',mimeType:'application/json',buffer:Buffer.from(data)})
      await click('open')
    }
    const open = async sidecar => {
      await choose(raw,sidecar)
      await loc('review').waitFor()
      await fits()
    }
    stage='open and inspect'
    await fits()
    assert.ok(await loc('open').isDisabled())
    await open(encode(record))
    assert.ok(await loc('title').evaluate(e => document.activeElement === e))
    assert.equal(await loc('sourceHash').textContent(),hash(raw))
    assert.equal(await loc('state').textContent(),'Visual review required')
    await loc('position').fill(String(index+1))
    await page.keyboard.press('Tab')
    assert.equal(await loc('word').textContent(),'*C')
    assert.ok((await loc('region').textContent()).includes(record.words[index].box[0]+', '))
    await loc('outline').focus()
    await page.keyboard.press('Space')
    assert.equal(await loc('overlay').getAttribute('visibility'),'hidden')
    await page.keyboard.press('Space')
    assert.equal(await loc('overlay').getAttribute('visibility'),'visible')
    await loc('zoom').selectOption('4')
    assert.ok(await loc('viewport').evaluate(e => e.scrollWidth > e.clientWidth))
    await page.setViewportSize({width:320,height:715})
    await page.emulateMedia({colorScheme:'dark'})
    await fits()
    await loc('zoom').selectOption('1')
    await click('prev')
    await click('next')
    assert.equal(await loc('word').textContent(),'*C')
    stage='correct and compare'
    assert.ok(await loc('save').isDisabled())
    await loc('alias').fill('test_reader')
    await loc('compared').check()
    assert.ok(await loc('save').isEnabled())
    await loc('correction').fill(correction)
    assert.ok(await loc('save').isDisabled())
    assert.ok(!await loc('compared').isChecked())
    await loc('compared').focus()
    await page.keyboard.press('Space')
    await page.keyboard.press('Tab')
    const [file] = await Promise.all([page.waitForEvent('download'),page.keyboard.press('Enter')])
    assert.match(file.suggestedFilename(),/^transcription-p3-[a-f0-9]{12}\.json$/)
    const saved = path.join(directory,'checked.json')
    await file.saveAs(saved)
    const body = fs.readFileSync(saved,'utf8')
    const review = JSON.parse(body)
    const expected = {...record,corrected:correction,review:'visually checked transcription',
      reviewed:review.reviewed,reviewer:'test_reader'}
    expected.review_sha256 = hash(encode(expected))
    assert.equal(body,encode(expected))
    if (engine) {
      const output = execFileSync(binary,[...command,'--check',saved],{
        input:raw,stdio:['pipe','pipe','pipe'],timeout:32000})
      const receipt = JSON.parse(output)
      assert.equal(receipt.reading_sha256,record.reading_sha256)
      assert.equal(receipt.review,review.review)
      assert.equal(receipt.corrected,undefined)
    }
    await click('clear')
    assert.equal(await loc('correction').inputValue(),'')
    assert.equal(await loc('sourceHash').textContent(),'')
    assert.equal(await loc('pixels').getAttribute('width'),'1')
    assert.equal(await loc('alias').inputValue(),'')
    await open(body)
    assert.equal(await loc('correction').inputValue(),correction)
    assert.ok(await loc('correction').evaluate(e => e.readOnly))
    assert.ok(!await loc('save').isVisible())
    await click('clear')
    stage='reject mismatched material'
    const wrong = Buffer.from(raw)
    wrong[0]^=1
    const invalidBox = structuredClone(record)
    invalidBox.words[0].box[2] = record.crop[2]+1
    delete invalidBox.reading_sha256
    invalidBox.reading_sha256 = hash(encode(invalidBox))
    const altered = structuredClone(record)
    altered.words[0].confidence = (altered.words[0].confidence+1)%101
    for (const [pixels, json] of [
      [wrong,encode(record)], [raw,encode({...record,page:4})],
      [raw,encode({...record,verified:true})], [raw,encode(invalidBox)], [raw,encode(altered)],
      [raw,encode({...review,corrected:'2'})], [raw,encode({...review,reviewer:'forged'})],
      [raw,'{"page":3,'+encode(record).slice(1)], [raw,encode(record).trimEnd()],
      [raw,'{}']
    ]) {
      await choose(pixels,json)
      await page.waitForSelector('#error:not(:empty)')
      assert.ok(!await loc('review').isVisible())
      assert.equal(await loc('sourceHash').textContent(),'')
      assert.equal(await loc('correction').inputValue(),'')
      assert.ok(await loc('save').isDisabled())
    }
    stage='clear during fingerprint check'
    await page.evaluate(() => {
      const digest = crypto.subtle.digest.bind(crypto.subtle)
      let calls = 0
      crypto.subtle.digest = async (...args) => {
        if (++calls === 1) await new Promise(resolve => { window.resumeHash=resolve })
        const result = await digest(...args)
        if (calls === 2) {
          crypto.subtle.digest = digest
          window.hashComplete = true
        }
        return result
      }
    })
    await choose(raw,encode(record))
    await page.waitForFunction(() => typeof window.resumeHash === 'function')
    await click('clear')
    await page.evaluate(() => window.resumeHash())
    await page.waitForFunction(() => window.hashComplete === true)
    assert.ok(!await loc('review').isVisible())
    assert.equal(await loc('sourceHash').textContent(),'')
    stage='inert text and cleanup'
    const inert = structuredClone(record)
    inert.words[0].text = '<img src="https://example.org/hidden">'
    delete inert.reading_sha256
    inert.reading_sha256 = hash(encode(inert))
    await open(encode(inert))
    assert.equal(await page.locator('img').count(),0)
    assert.equal(await loc('word').textContent(),inert.words[0].text)
    await click('clear')
    await fits()
    assert.equal(await page.evaluate(() => localStorage.length + sessionStorage.length),0)
    assert.equal(downloads,1)
    assert.equal(errors,0)
    assert.equal(external,0)
    console.log((engine ? 'Local OCR and Go replay' : 'Synthetic reading') +
      ' · unit correction, 10 malformed records, 320 px, keyboard, zero external requests')
  } finally {
    await browser.close()
    fs.rmSync(directory,{recursive:true,force:true})
  }
}

run().catch(() => {
  console.error('Offline scan comparison failed during '+stage)
  process.exitCode=1
})
