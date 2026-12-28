const browserAuth=require('../browser-auth.cjs');
// Compatibility acceptance for valid legacy YAML configurations.
const {chromium}=require(require.resolve('playwright',{paths:[__dirname,`${__dirname}/../clock`]}));
const assert=require('node:assert/strict'),fs=require('node:fs/promises'),path=require('node:path'),net=require('node:net'),{spawn}=require('node:child_process');
(async()=>{
 const dir=await fs.mkdtemp('/tmp/flare-editor-legacy-'),socket=net.createServer();await new Promise(r=>socket.listen(0,'127.0.0.1',r));const port=socket.address().port;await new Promise(r=>socket.close(r));const base=`http://127.0.0.1:${port}`;
 await fs.writeFile(path.join(dir,'apps.yml'),'links:\n- name: Application\n  link: http://nas:8080\n');
 await fs.writeFile(path.join(dir,'bookmarks.yml'),'categories:\n- id: apps\n  title: Legacy named group\nlinks:\n- name: Explicit bookmark\n  link: custom://nas/explicit\n  category: apps\n- name: Implicit bookmark\n  link: http://nas/default?q=1#f\n  private: true\n');
 const child=spawn(process.env.FLARE_BINARY,[],{cwd:dir,env:{...process.env,FLARE_PORT:String(port),...browserAuth.credentials,FLARE_OFFLINE:'true',FLARE_BASELINE:'1'}});let log='';child.stdout.on('data',b=>log+=b);child.stderr.on('data',b=>log+=b);let browser;
 try{
  for(let i=0;i<100;i++){if(child.exitCode!==null)throw Error(log);try{if((await fetch(base+'/ping')).ok)break}catch{}await new Promise(r=>setTimeout(r,100));}
  browser=await chromium.launch({headless:true,executablePath:process.env.CHROMIUM_EXECUTABLE||undefined,args:['--no-sandbox','--disable-dev-shm-usage','--disable-gpu']});
  const page=await browser.newPage({viewport:{width:390,height:844},hasTouch:true,isMobile:true});page.setDefaultTimeout(8000);const errors=[];page.on('pageerror',e=>errors.push(e.message));
  const document=async()=>await(await page.request.get(base+'/editor/document')).json();
  const post=(data)=>browserAuth.post(page,base+'/editor/document',{headers:{'X-Flare-Editor':'1'},data});
  async function load(){await page.goto(base+'/editor');await page.waitForFunction(()=>!!window.document.querySelector('#container-bookmarks .handsontable')&&!!window.FlareEditorLegacy?.entriesTable);}
  async function save(){page.once('dialog',d=>d.accept());await page.locator('.update-data').first().click();await page.waitForFunction(()=>window.document.getElementById('save-status').textContent==='全部数据已保存');}
  async function editCell(name,prop,value){const row=await page.evaluate(target=>{const t=window.FlareEditorLegacy.entriesTable;for(let r=0;r<t.countRows();r++)if(t.getDataAtRowProp(r,'Name')===target)return r;return -1;},name);assert.notEqual(row,-1,`missing row: ${name}`);await page.evaluate(args=>window.FlareEditorLegacy.entriesTable.setDataAtRowProp(args.r,args.p,args.v),{r:row,p:prop,v:value});}
  await browserAuth.login(page,base);await load();
  // A category ID colliding with the application location stays a bookmark group.
  let doc=await document();assert.equal(doc.apps.length,1);assert.equal(doc.bookmarks.find(b=>b.Name==='Explicit bookmark').Category,'apps');assert.equal(doc.bookmarks.find(b=>b.Name==='Implicit bookmark').Category,'');
  await editCell('Explicit bookmark','Name','Explicit renamed');await save();doc=await document();assert.equal(doc.apps.length,1);assert.equal(doc.bookmarks.find(b=>b.Name==='Explicit renamed').Category,'apps');
  // A table save round-trip leaves the persisted document untouched.
  const before=await document();await editCell('Explicit renamed','URL','custom://nas/roundtrip');await save();await editCell('Explicit renamed','URL','custom://nas/explicit');await save();doc=await document();assert.deepEqual({apps:doc.apps,bookmarks:doc.bookmarks,categories:doc.categories},{apps:before.apps,bookmarks:before.bookmarks,categories:before.categories});
  // Removing all named groups remains a valid legacy document when its links
  // are implicit. An application-only edit must not force reclassification.
  const implicit=doc.bookmarks.find(b=>b.Name==='Implicit bookmark');assert.equal(implicit.Private,true);
  const response=await post({...doc,categories:[],bookmarks:[implicit]});assert.equal(response.status(),200);
  await load();await editCell('Application','Name','Application changed');await save();doc=await document();assert.equal(doc.categories?.length||0,0);assert.equal(doc.apps[0].Name,'Application changed');assert.equal(doc.bookmarks.length,1);assert.equal(doc.bookmarks[0].Category,'');assert.equal(doc.bookmarks[0].Private,true);
  // New rows added through the table stay uncategorized without a group.
  await page.locator('#add-bookmark').click();const added=await page.evaluate(()=>window.FlareEditorLegacy.entriesTable.countRows()-1);await page.evaluate(r=>{const t=window.FlareEditorLegacy.entriesTable;t.setDataAtRowProp(r,'Name','New uncategorized');t.setDataAtRowProp(r,'URL','custom://nas/new?q=1#x');},added);await save();doc=await document();assert.equal(doc.bookmarks.length,2);assert.ok(doc.bookmarks.every(b=>b.Category===''));
  // Nonempty missing IDs are still rejected; compatibility is not a blanket bypass.
  doc.bookmarks[0].Category='missing';const invalid=await post(doc);assert.equal(invalid.status(),422);
  const yaml=await fs.readFile(path.join(dir,'bookmarks.yml'),'utf8');assert.equal(/\n\s+category:/.test(yaml),false);
  assert.deepEqual(errors,[]);console.log('PASS: category ID apps, implicit first-group filtering, unclassified links, no groups, app-only edits, add/edit preservation and unknown-ID rejection');
 }finally{if(browser)await browser.close();child.kill();await fs.rm(dir,{recursive:true,force:true});}
})().catch(e=>{console.error(e);process.exitCode=1;});
