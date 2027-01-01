(function(){
'use strict';
const $=id=>document.getElementById(id);
const messageNode=$('editor-messages');
let messages={};
try{messages=JSON.parse(messageNode?.dataset.messages||'{}')}catch{messages={}}
function t(key,params={}){
 const template=messages[key]||key;
 return template.replace(/\{([^{}]+)\}/g,(_,name)=>params[name]??'');
}
const trusted=document.querySelector('meta[name=trusted-mode]')?.content==='true';
const defaultPrivate=!trusted;
const appLocation='apps';
const uncategorizedLocation='category:';
const reservedCategory='[Flare 应用]';
// 右键菜单：内置项沿用预设；「选择图标」仅当选区落在 Icon 列时可用。
const contextMenu={
 items:{
  'row_above':{},
  'row_below':{},
  'sp1':{name:'---------'},
  'choose_icon':{
   name(){return t('editor.choose_icon')+'…'},
   disabled(){
    const range=this.getSelectedRangeLast();
    const iconColumn=this.getSettings().columns.findIndex(column=>column.data==='Icon');
    return !range||range.from.col!==iconColumn||range.to.col!==iconColumn;
   },
   callback(){
    const range=this.getSelectedRangeLast();
    if(range)openIconPicker(range.from.row);
   }
  },
  'sp2':{name:'---------'},
  'remove_row':{},
  'sp3':{name:'---------'},
  'undo':{},
  'redo':{},
  'sp4':{name:'---------'},
  'cut':{},
  'copy':{}
 }
};
const tableOptions={
 rowHeaders:true,
 manualRowMove:true,
 manualColumnMove:false,
 contextMenu,
 outsideClickDeselects:false,
 hiddenRows:{indicators:false},
 licenseKey:'non-commercial-and-evaluation',
 height:'auto',
 language:document.documentElement.lang.startsWith('zh')?'zh-CN':'en-US'
};
let currentDocument=null;
let dirty=false;
let loading=false;
let saving=false;
let tableBookmarks=null;
// 分类不再使用表格编辑，改为内存数据 + 弹窗管理；保存时随条目一起提交。
let workingCategories=[];
let migrationID=null;
let selected=[];
let selectedColumn=0;
let currentFilter='all';
let filterText='';
function el(tag,text,className){
 const node=document.createElement(tag);
 if(text!==undefined)node.textContent=text;
 if(className)node.className=className;
 return node;
}
function button(label,onclick,className){
 const node=el('button',label,className?`ui-btn ${className}`:'ui-btn');
 node.type='button';
 node.onclick=onclick;
 return node;
}
function setStatus(text,error=false){
 const node=$('save-status');
 node.textContent=text;
 node.dataset.error=String(error);
}
function markDirty(){
 if(loading)return;
 dirty=true;
 setStatus(t('editor.unsaved_changes'));
}
function rows(table){
 const output=[];
 for(let row=0;row<table.countRows();row++)output.push({...table.getSourceDataAtRow(table.toPhysicalRow(row))});
 return output;
}
function newCategoryID(){
 if(globalThis.crypto?.randomUUID)return 'category-'+crypto.randomUUID();
 return 'category-'+Date.now().toString(36)+'-'+Math.random().toString(36).slice(2,10);
}
function ensureRowDefaults(table,index,amount){
 for(let row=index;row<index+amount;row++){
  if(!table.getDataAtRowProp(row,'Location'))table.setDataAtRowProp(row,'Location',appLocation);
  if(table.getDataAtRowProp(row,'Private')==null)table.setDataAtRowProp(row,'Private',defaultPrivate);
 }
}
function fillCategoryIDs(){
 const seen=new Set();
 for(const category of workingCategories){
  if(!category.ID||seen.has(category.ID))category.ID=newCategoryID();
  seen.add(category.ID);
 }
}
function locationLabels(){
 const labels={
  [appLocation]:t('editor.applications'),
  [uncategorizedLocation]:t('editor.uncategorized_bookmarks')
 };
 for(const category of workingCategories){
  if(category.ID)labels['category:'+category.ID]=String(category.Name??'');
 }
 return labels;
}
function updateEntryLocations(){
 if(!tableBookmarks)return;
 tableBookmarks.updateSettings({columns:bookmarkColumns()});
 tableBookmarks.render();
}
function migrateMissingLocations(){
 if(!tableBookmarks)return;
 const valid=new Set(Object.keys(locationLabels()));
 for(let row=0;row<tableBookmarks.countRows();row++){
  const location=tableBookmarks.getDataAtRowProp(row,'Location');
  if(location&&String(location).startsWith('category:')&&location!==uncategorizedLocation&&!valid.has(location)){
   tableBookmarks.setDataAtRowProp(row,'Location',appLocation);
  }
 }
}
function locationRenderer(instance,td,row,col,prop,value,cellProperties){
 const labels=locationLabels();
 Handsontable.renderers.TextRenderer(instance,td,row,col,prop,labels[value]||t('editor.missing_category',{location:value}),cellProperties);
}
// 图标列渲染器：TextRenderer 先清空单元格，再于左侧挂一个 16px 预览，每次渲染不会重复挂载。
// 内置图标走 FlareEditorIcons（SVG 遮罩）；URL 型图标直接 <img>；其它无法解析的名称不留占位。
function iconRenderer(instance,td,row,col,prop,value,cellProperties){
 Handsontable.renderers.TextRenderer(instance,td,row,col,prop,value,cellProperties);
 const name=String(value??'').trim();
 if(!name)return;
 const preview=el('span',undefined,'icon-cell-preview');
 const image=()=>{
  const node=document.createElement('img');
  node.className='icon-cell-image';
  node.alt='';
  node.loading='lazy';
  node.src=name;
  return node;
 };
 if(/^https?:\/\//i.test(name)){
  preview.append(image());
 }else if(window.FlareEditorIcons){
  let failed=false;
  preview.append(window.FlareEditorIcons.create(name,icon=>{
   if(failed)return;
   failed=true;
   icon.remove();
  }));
 }
 td.prepend(preview);
}
function bookmarkColumns(){
 const labels=locationLabels();
 const columns=[
  {data:'Name',type:'text'},
  {data:'URL',type:'text'},
  {data:'Location',editor:'select',selectOptions:labels,renderer:locationRenderer},
  {data:'Icon',type:'text',renderer:iconRenderer},
  {data:'Desc',type:'text'}
 ];
 // 免登录模式服务端拒绝任何私有内容，私有列只在登录模式下显示。
 if(!trusted)columns.push({data:'Private',type:'checkbox'});
 return columns;
}
function changed(changes,source){
 if(!loading&&source!=='loadData'&&changes)markDirty();
}
function selectRows(r1,c1,r2){
 selected=Array.from({length:Math.abs(r2-r1)+1},(_,index)=>Math.min(r1,r2)+index).filter(row=>row>=0&&row<tableBookmarks.countRows()&&!tableBookmarks.getPlugin('hiddenRows').isHidden(row));
 selectedColumn=Math.max(0,c1);
 updateButtons();
}
// ---- 类型筛选与统计 ----
function entryKind(location){return location===appLocation?'apps':'bookmarks';}
function rowMatchesText(row){
 for(const prop of['Name','URL','Desc','Icon']){
  if(String(tableBookmarks.getDataAtRowProp(row,prop)??'').toLowerCase().includes(filterText))return true;
 }
 return false;
}
function applyFilter(){
 if(!tableBookmarks)return;
 const plugin=tableBookmarks.getPlugin('hiddenRows');
 const total=tableBookmarks.countRows();
 const all=Array.from({length:total},(_,index)=>index);
 const hidden=all.filter(row=>{
  if(currentFilter!=='all'&&entryKind(tableBookmarks.getDataAtRowProp(row,'Location'))!==currentFilter)return true;
  return filterText!==''&&!rowMatchesText(row);
 });
 plugin.showRows(all);
 if(hidden.length)plugin.hideRows(hidden);
}
function setFilter(filter){
 currentFilter=filter;
 document.querySelectorAll('.filter-chips .ui-chip').forEach(chip=>chip.classList.toggle('active',chip.dataset.filter===filter));
 applyFilter();
}
function refreshStats(){
 if(!tableBookmarks)return;
 let apps=0,bookmarks=0;
 for(let row=0;row<tableBookmarks.countRows();row++){
  if(entryKind(tableBookmarks.getDataAtRowProp(row,'Location'))==='apps')apps++;else bookmarks++;
 }
 $('entry-stats').textContent=t('editor.entry_stats',{total:apps+bookmarks,apps,bookmarks});
 const chipApps=document.querySelector('.filter-chips [data-filter=apps]');
 const chipBookmarks=document.querySelector('.filter-chips [data-filter=bookmarks]');
 if(chipApps)chipApps.textContent=t('editor.filter_apps')+' '+apps;
 if(chipBookmarks)chipBookmarks.textContent=t('editor.filter_bookmarks')+' '+bookmarks;
}
function refreshTableMeta(){
 applyFilter();
 refreshStats();
}
function createTable(entries){
 loading=true;
 const headers=[t('editor.name'),t('editor.address'),t('editor.category'),t('editor.icon'),t('editor.description')];
 const widths=[180,260,150,100,200];
 if(!trusted){
  headers.push(t('privacy.private'));
  widths.push(70);
 }
 tableBookmarks=new Handsontable($('container-bookmarks'),{
  ...tableOptions,
  data:entries,
  dataSchema:{Name:'',URL:'',Location:appLocation,Icon:'',Desc:'',Private:defaultPrivate},
  colHeaders:headers,
  columns:bookmarkColumns(),
  colWidths:widths,
  stretchH:'all',
  search:true,
  afterCreateRow(index,amount){ensureRowDefaults(tableBookmarks,index,amount);refreshTableMeta();markDirty();},
  afterRemoveRow(){refreshTableMeta();markDirty();},
  afterChange(changes,source){changed(changes,source);if(changes&&changes.some(change=>change[1]==='Location'))refreshTableMeta();},
  afterRowMove(){refreshTableMeta();markDirty();},
  afterSelectionEnd:selectRows
 });
 refreshTableMeta();
 // 文本筛选与类型芯片叠加：search 插件只负责高亮，行可见性统一由 applyFilter 计算。
 $('search').addEventListener('input',event=>{
  filterText=event.target.value.trim().toLowerCase();
  tableBookmarks.getPlugin('search').query(event.target.value);
  applyFilter();
 });
 loading=false;
}
function editorOpened(){
 const editor=tableBookmarks?.getActiveEditor();
 return editor?.isOpened()?editor:null;
}
function finishEditing(){
 const editor=editorOpened();
 if(editor)editor.finishEditing(false);
}
function beginEditing(row,column){
 tableBookmarks.selectCell(row,column);
 const editor=tableBookmarks.getActiveEditor();
 if(editor){
  editor.beginEditing();
  editor.focus();
 }
}
// ---- 分类弹窗 ----
function countCategoryEntries(id){
 if(!tableBookmarks)return 0;
 const location='category:'+id;
 let count=0;
 for(let row=0;row<tableBookmarks.countRows();row++){
  if(tableBookmarks.getDataAtRowProp(row,'Location')===location)count++;
 }
 return count;
}
function validCategoryName(name,id){
 const trimmed=String(name??'').trim();
 return trimmed!==''&&trimmed!==reservedCategory&&!workingCategories.some(c=>c.ID!==id&&String(c.Name??'').trim()===trimmed);
}
function migrationDestinations(select,exclude){
 const add=(value,label)=>{
  const option=document.createElement('option');
  option.value=value;
  option.textContent=label;
  select.append(option);
 };
 add(appLocation,t('editor.applications'));
 add(uncategorizedLocation,t('editor.uncategorized_bookmarks'));
 for(const category of workingCategories){
  if(category.ID!==exclude)add('category:'+category.ID,category.Name);
 }
}
function removeCategory(id,destination){
 if(tableBookmarks){
  const from='category:'+id;
  for(let row=0;row<tableBookmarks.countRows();row++){
   if(tableBookmarks.getDataAtRowProp(row,'Location')===from){
    tableBookmarks.setDataAtRowProp(row,'Location',destination||appLocation);
   }
  }
 }
 workingCategories=workingCategories.filter(c=>c.ID!==id);
 migrationID=null;
 updateEntryLocations();
 renderCategories();
 markDirty();
}
function renderCategories(){
 const list=$('category-list');
 list.replaceChildren();
 if(!workingCategories.length)list.append(el('p',t('editor.no_bookmark_categories_yet'),'muted'));
 workingCategories.forEach((category,index)=>{
  const row=el('div',undefined,'category'),top=el('div',undefined,'category-top');
  const input=el('input',undefined,'ui-input');
  input.value=category.Name;
  input.setAttribute('aria-label',t('editor.category_name_label',{number:index+1}));
  input.dataset.category=category.ID;
  const error=el('p',undefined,'field-error');
  input.onchange=()=>{
   if(!validCategoryName(input.value,category.ID)){
    error.textContent=t('editor.the_name_must_not_be_empty_duplicated_or_reserved');
    input.setAttribute('aria-invalid','true');
    return;
   }
   category.Name=input.value.trim();
   error.textContent='';
   input.removeAttribute('aria-invalid');
   updateEntryLocations();
   markDirty();
  };
  top.append(input);
  const privacy=el('input');
  privacy.type='checkbox';
  privacy.checked=!!category.Private;
  privacy.onchange=()=>{category.Private=privacy.checked;markDirty();};
  const label=el('label',t('privacy.private'));
  label.prepend(privacy);
  top.append(label);
  row.append(top,error);
  const tools=el('div',undefined,'category-tools');
  const count=countCategoryEntries(category.ID);
  tools.append(el('span',t('editor.bookmark_count',{count})));
  for(const [labelText,offset] of [[t('editor.move_up'),-1],[t('editor.move_down'),1]]){
   const move=button(labelText,()=>{
    const target=index+offset;
    [workingCategories[index],workingCategories[target]]=[workingCategories[target],workingCategories[index]];
    renderCategories();
    markDirty();
    $('categories-dialog').querySelectorAll('[data-category]')[target]?.focus();
   });
   move.disabled=index+offset<0||index+offset>=workingCategories.length;
   tools.append(move);
  }
  tools.append(button(t('editor.delete'),()=>{
   if(count){
    migrationID=category.ID;
    renderCategories();
   }else if(window.confirm(t('editor.delete_empty_category',{name:category.Name}))){
    removeCategory(category.ID,null);
   }
  },'danger'));
  row.append(tools);
  if(migrationID===category.ID){
   const migration=el('div',undefined,'migration');
   migration.append(el('p',t('editor.category_migration_hint',{count})));
   const select=el('select');
   select.setAttribute('aria-label',t('editor.move_to'));
   migrationDestinations(select,category.ID);
   const actions=el('div',undefined,'dialog-actions');
   actions.append(
    button(t('editor.cancel'),()=>{migrationID=null;renderCategories();}),
    button(t('editor.move_and_delete'),()=>{
     if(!select.value)return select.focus();
     removeCategory(category.ID,select.value);
    },'danger')
   );
   migration.append(select,actions);
   row.append(migration);
  }
  list.append(row);
 });
}
function openCategories(){
 migrationID=null;
 $('category-error').textContent='';
 renderCategories();
 $('categories-dialog').showModal();
}
// ---- 图标选择弹窗 ----
let iconPickerRow=-1;
let iconPickerOffset=0;
let iconPickerRequest=0;
let iconPickerTimer;
let iconPickerController;
function openIconPicker(row){
 iconPickerRow=row;
 iconPickerOffset=0;
 const search=$('icon-picker-search');
 search.value='';
 $('icon-picker').showModal();
 search.focus();
 loadIconPicker();
}
function dismissIconPicker(){
 iconPickerRequest++;
 iconPickerController?.abort();
 clearTimeout(iconPickerTimer);
 $('icon-picker').close();
}
async function loadIconPicker(){
 const current=++iconPickerRequest;
 iconPickerController?.abort();
 iconPickerController=new AbortController();
 const grid=$('icon-picker-grid'),status=$('icon-picker-status'),prev=$('icon-picker-prev'),next=$('icon-picker-next');
 grid.replaceChildren();
 prev.disabled=true;
 next.disabled=true;
 status.textContent=t('editor.loading_icons');
 try{
  const response=await fetch('/editor/icons?'+new URLSearchParams({q:$('icon-picker-search').value,offset:String(iconPickerOffset)}),{signal:iconPickerController.signal,cache:'no-store'});
  if(!response.ok||response.redirected||!(response.headers.get('content-type')||'').includes('application/json'))throw Error(t('editor.cannot_load_icons_check_your_session_and_retry'));
  const result=await response.json();
  if(current!==iconPickerRequest)return;
  status.textContent=result.total?t('editor.icon_result_count',{total:result.total,start:iconPickerOffset+1,end:iconPickerOffset+result.names.length}):t('editor.no_icons_found_try_another_english_keyword');
  const currentIcon=String(tableBookmarks?.getDataAtRowProp(iconPickerRow,'Icon')??'').toLowerCase();
  for(const name of result.names){
   const choice=document.createElement('button');
   choice.type='button';
   choice.className='icon-choice';
   choice.setAttribute('aria-label',t('editor.choose_named_icon',{name}));
   choice.setAttribute('aria-pressed',String(currentIcon===name));
   const image=window.FlareEditorIcons.create(name,icon=>{icon.remove();choice.append(el('span',t('editor.preview_unavailable')));});
   choice.append(image,el('span',name));
   choice.onclick=()=>{
    if(iconPickerRow>=0)tableBookmarks.setDataAtRowProp(iconPickerRow,'Icon',name);
    dismissIconPicker();
   };
   grid.append(choice);
  }
  prev.disabled=iconPickerOffset===0;
  next.disabled=iconPickerOffset+result.names.length>=result.total;
 }catch(error){
  if(current!==iconPickerRequest||error.name==='AbortError')return;
  status.textContent=error.message;
  grid.append(button(t('editor.retry'),loadIconPicker));
 }
}
function bindIconPicker(){
 const search=$('icon-picker-search');
 search.addEventListener('input',()=>{
  iconPickerOffset=0;
  clearTimeout(iconPickerTimer);
  iconPickerRequest++;
  iconPickerController?.abort();
  $('icon-picker-grid').replaceChildren();
  $('icon-picker-prev').disabled=true;
  $('icon-picker-next').disabled=true;
  iconPickerTimer=setTimeout(loadIconPicker,180);
 });
 $('icon-picker-prev').addEventListener('click',()=>{iconPickerOffset=Math.max(0,iconPickerOffset-48);loadIconPicker();search.focus();});
 $('icon-picker-next').addEventListener('click',()=>{iconPickerOffset+=48;loadIconPicker();search.focus();});
 $('icon-picker-close').addEventListener('click',dismissIconPicker);
 $('icon-picker').addEventListener('cancel',event=>{event.preventDefault();dismissIconPicker();});
}
function closeCategories(){
 const dialog=$('categories-dialog');
 const invalid=dialog.querySelector('[aria-invalid="true"]');
 if(invalid){
  invalid.focus();
  return;
 }
 if($('new-category-name').value.trim()&&!window.confirm(t('editor.discard_the_new_category_name_that_has_not_been')))return;
 $('new-category-name').value='';
 migrationID=null;
 dialog.close();
}
function bindCategoryDialog(){
 $('manage-categories').addEventListener('click',()=>{if(!saving)openCategories();});
 $('category-add-form').addEventListener('submit',event=>{
  event.preventDefault();
  const input=$('new-category-name');
  const name=input.value.trim();
  if(!validCategoryName(name,'')){
   $('category-error').textContent=t('editor.the_name_must_not_be_empty_duplicated_or_reserved');
   input.focus();
   return;
  }
  workingCategories.push({ID:newCategoryID(),Name:name,Private:defaultPrivate});
  input.value='';
  $('category-error').textContent='';
  updateEntryLocations();
  renderCategories();
  markDirty();
 });
 $('close-categories').addEventListener('click',closeCategories);
 $('categories-dialog').addEventListener('cancel',event=>{
  event.preventDefault();
  closeCategories();
 });
}
// ---- 校验与保存 ----
function validateDocument(categories,entries){
 const names=new Set(),ids=new Set();
 for(let row=0;row<categories.length;row++){
  const category=categories[row],name=String(category.Name??'').trim(),id=String(category.ID??'');
  if(!id||ids.has(id))return {table:'category',row,column:0,message:t('editor.category_id_is_missing_or_duplicated')};
  if(!name||name===reservedCategory||names.has(name))return {table:'category',row,column:0,message:t('editor.category_names_must_not_be_empty_duplicated_or_reserved')};
  ids.add(id);names.add(name);
 }
 const labels=locationLabels();
 for(let row=0;row<entries.length;row++){
  const entry=entries[row];
  if(!String(entry.Name??'').trim())return {table:'bookmark',row,column:0,message:t('editor.enter_a_name_or_delete_the_empty_row')};
  if(!String(entry.URL??'').trim())return {table:'bookmark',row,column:1,message:t('editor.enter_an_address_or_delete_the_empty_row')};
  if(!Object.hasOwn(labels,entry.Location))return {table:'bookmark',row,column:2,message:t('editor.choose_a_valid_location')};
 }
 return null;
}
function focusInvalid(error){
 if(error.table==='category'){
  if(!$('categories-dialog').open)openCategories();
  const input=$('categories-dialog').querySelectorAll('[data-category]')[error.row];
  if(input){
   input.setAttribute('aria-invalid','true');
   input.focus();
  }
  setStatus(t('editor.row_error',{row:error.row+1,error:error.message}),true);
  return;
 }
 tableBookmarks.selectCell(error.row,error.column);
 tableBookmarks.scrollViewportTo(error.row,error.column);
 setStatus(t('editor.row_error',{row:error.row+1,error:error.message}),true);
}
// 全空行（名称/地址/图标/描述均为空）按旧版语义视为已删除，保存时直接剔除。
function isBlankRow(entry){
 return ['Name','URL','Icon','Desc'].every(key=>!String(entry[key]??'').trim());
}
function buildPayload(){
 finishEditing();
 fillCategoryIDs();
 const categories=workingCategories.map(item=>({...item}));
 const entries=rows(tableBookmarks).filter(entry=>!isBlankRow(entry));
 const invalid=validateDocument(categories,entries);
 if(invalid){focusInvalid(invalid);return null}
 const documentData={version:currentDocument.version,categories,apps:[],bookmarks:[]};
 for(const source of entries){
  const {Location,...entry}=source;
  if(Location===appLocation){
   entry.Category='';
   documentData.apps.push(entry);
  }else{
   entry.Category=Location===uncategorizedLocation?'':String(Location).slice('category:'.length);
   documentData.bookmarks.push(entry);
  }
 }
 return documentData;
}
async function csrfToken(){
 try{
  const response=await fetch('/editor/csrf',{cache:'no-store',redirect:'error'});
  if(response.ok){
   const body=await response.json();
   if(body.csrfToken)return body.csrfToken;
  }
 }catch{}
 return document.querySelector('meta[name=csrf-token]')?.content||'';
}
// 首次提交不带 X-Flare-Confirm-Public；只有服务端返回 409 PUBLIC_CONFIRMATION_REQUIRED
// 时才弹确认框，用户同意后重新取 CSRF 并带确认头重试一次。
async function postDocument(body,confirmPublic){
 const headers={'Content-Type':'application/json','X-Flare-Editor':'1','X-CSRF-Token':await csrfToken()};
 if(confirmPublic)headers['X-Flare-Confirm-Public']='1';
 return fetch('/editor/document',{method:'POST',cache:'no-store',headers,body:JSON.stringify(body)});
}
async function save(){
 if(saving||!currentDocument)return;
 const body=buildPayload();
 if(!body)return;
 if(!dirty){setStatus(t('editor.all_data_saved'));return}
 saving=true;
 setStatus(t('editor.saving'));
 try{
  let response=await postDocument(body,false);
  let text=await response.text();
  let result={};
  try{result=JSON.parse(text)}catch{}
  if(response.status===409&&result.code==='PUBLIC_CONFIRMATION_REQUIRED'){
   if(!window.confirm(t('privacy.save_confirm'))){setStatus(t('editor.unsaved_changes'));return}
   response=await postDocument(body,true);
   text=await response.text();
   result={};
   try{result=JSON.parse(text)}catch{}
  }
  if(!response.ok)throw new Error(result.error||text||t('editor.save_failed_please_retry'));
  if(!result.saved||!result.document)throw new Error(t('editor.save_failed_please_retry'));
  currentDocument=result.document;
  dirty=false;
  for(let row=tableBookmarks.countRows()-1;row>=0;row--){
   if(isBlankRow(tableBookmarks.getSourceDataAtRow(tableBookmarks.toPhysicalRow(row))))tableBookmarks.alter('remove_row',row,1);
  }
  setStatus(t('editor.all_data_saved'));
 }catch(error){
  setStatus(error instanceof Error?error.message:String(error),true);
 }finally{
  saving=false;
 }
}
function addRow(location){
 finishEditing();
 if(currentFilter!=='all'&&location&&entryKind(location)!==currentFilter)setFilter('all');
 // 新行是空行，任何文本筛选都会把它藏起来；添加前清空文本筛选保证新行可见。
 if(filterText){
  $('search').value='';
  filterText='';
  tableBookmarks.getPlugin('search').query('');
 }
 const row=tableBookmarks.countRows();
 tableBookmarks.alter('insert_row',row,1);
 if(location)tableBookmarks.setDataAtRowProp(row,'Location',location);
 beginEditing(row,0);
}
function deleteRows(){
 finishEditing();
 const rowsToDelete=[...selected].sort((a,b)=>b-a);
 if(!rowsToDelete.length)return;
 if(!window.confirm(t('editor.confirm_delete_selected_rows',{count:rowsToDelete.length})))return;
 for(const row of rowsToDelete)tableBookmarks.alter('remove_row',row,1);
 selected=[];
 updateButtons();
}
function editSelection(){
 finishEditing();
 if(!selected.length)return;
 beginEditing(selected[0],selectedColumn);
}
function updateButtons(){
 $('edit-bookmark').disabled=!selected.length;
 $('delete-bookmark').disabled=!selected.length;
}
function bindControls(){
 $('add-app').addEventListener('click',()=>addRow(appLocation));
 $('add-bookmark').addEventListener('click',()=>addRow(uncategorizedLocation));
 document.querySelectorAll('.filter-chips .ui-chip').forEach(chip=>chip.addEventListener('click',()=>setFilter(chip.dataset.filter)));
 $('edit-bookmark').addEventListener('click',editSelection);
 $('delete-bookmark').addEventListener('click',deleteRows);
 document.querySelectorAll('.update-data').forEach(node=>node.addEventListener('click',save));
 bindCategoryDialog();
 bindIconPicker();
}
function showRecoveryWarning(){
 const warning=$('recovery-warning');
 if(!warning)return;
 const paths=currentDocument?.RecoveryPaths||[];
 warning.hidden=!paths.length;
 if(paths.length)warning.textContent=t('editor.recovery_paths_warning',{paths:paths.join(', ')});
}
async function load(){
 setStatus(t('editor.loading_data'));
 try{
  const response=await fetch('/editor/document',{cache:'no-store'});
  if(!response.ok)throw new Error(await response.text()||response.statusText);
  currentDocument=await response.json();
  const entries=[
   ...currentDocument.apps.map(item=>({...item,Location:appLocation})),
   ...currentDocument.bookmarks.map(item=>({...item,Location:item.Category?'category:'+item.Category:uncategorizedLocation}))
  ];
  workingCategories=currentDocument.categories.map(item=>({...item}));
  createTable(entries);
  window.FlareEditorLegacy={
   get entriesTable(){return tableBookmarks},
   get categories(){return workingCategories},
   get dirty(){return dirty},
   openCategories,
   save
  };
  bindControls();
  showRecoveryWarning();
  dirty=false;
  setStatus(t('editor.data_loaded'));
 }catch(error){
  setStatus(t('editor.table_load_failed')+' '+(error instanceof Error?error.message:String(error)),true);
 }
}
window.addEventListener('beforeunload',event=>{
 if(dirty){
  event.preventDefault();
  event.returnValue='';
 }
});
// Ctrl+S / Cmd+S 保存；保存进行中忽略重复触发。
document.addEventListener('keydown',event=>{
 if((event.ctrlKey||event.metaKey)&&!event.altKey&&!event.shiftKey&&String(event.key).toLowerCase()==='s'){
  event.preventDefault();
  if(!saving)save();
 }
});
document.addEventListener('DOMContentLoaded',load,{once:true});
})();
