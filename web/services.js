'use strict'
const serviceExamples={
 facebook:['Facebook','facebook.com\nfacebook.net\nfbcdn.net\nfb.com'],
 claude:['Claude','claude.ai\nanthropic.com\nclaudeusercontent.com']
}
function serviceForm(s){
 const fresh=!s
 show(s||{Name:'Добавить сервис',ID:'new',Custom:true},
 '<form id="customService">'+(fresh?'<div class="actions">'+button('example','Facebook','','','facebook')+button('example','Claude','','','claude')+'</div><p>Начните с примера или введите свои данные. Проверьте домены перед отправкой.</p>':'')+
 '<label>Название<input name="Name" required maxlength="48" value="'+esc(s?.Name)+'" placeholder="Claude"></label>'+
 (fresh?'<label>Код сервиса<input name="Code" required maxlength="31" pattern="[a-z][a-z0-9\\-]{0,30}" placeholder="claude"></label><small>Латинские строчные буквы, цифры и дефис. В RouterOS добавится префикс svc-.</small>':'')+
 '<label>Домены, IPv4 или CIDR<textarea required rows="7" name="Manual" placeholder="claude.ai&#10;full:api.anthropic.com">'+esc((s?.Manual||[]).join('\n'))+'</textarea></label><p>По одной записи на строку. Домен включает поддомены. Для точного имени добавьте full: в начале.</p><div class="actions"><button class="primary">Сохранить локально</button></div></form>')
}
async function saveCustom(f,fields){
 const id=await api(service==='new'?'createService':'saveService',fields.Code||service,{Name:fields.Name,Manual:fields.Manual})
 await reload();detail(state.Services.find(x=>x.ID===id));message('Список сохранён. Сравните его с RouterOS.')
}
function routeEditor(s){
 if(s.ID==='youtube'&&!state.RouteTemplate){
  return '<div class="routing"><h3>Проксирование YouTube</h3><p>Оставьте оба правила в WinBox. При переносе панель изменит только комментарии и сохранит условия для остальных сервисов.</p><div class="actions">'+button('adoptPreview','Перенести правила в XGM','router','',s.ID)+'</div><small>Сначала откроется предпросмотр. Изменения потребуют подтверждения.</small></div>'
 }
 return '<div class="routing"><h3>Проксирование</h3><p>'+(state.RouteTemplate?'Используются сохранённые условия YouTube.':'Используются условия пары правил YouTube.')+' Ручные правила не меняются.</p>'+
 '<label for="routeMode">Режим XGM</label><select id="routeMode">'+[['off','Без правил XGM'],['web','Веб · TCP 80, 443 и UDP 443'],['all','TCP и UDP · все порты']].map(([v,t])=>'<option value="'+v+'" '+(v===(s.Route||'off')?'selected':'')+'>'+t+'</option>').join('')+'</select>'+
 '<div class="actions">'+button('routePreview','Сравнить правила','router','',s.ID)+'</div><small>Сначала отправьте список. Общие IP могут затронуть и другие сайты.</small></div>'
}
function rulePreview(s,p,clean){
 plan=p
 if(p.Mode==='adopt'){
  const items=(p.Add||[]).map(x=>'<li><b>'+esc(x.ID)+'</b> · '+esc(x.Value||'Без комментария')+' → <code>'+esc(x.Fields.comment)+'</code></li>').join('')
  const fields=Object.entries(p.Scope).map(([k,v])=>'<dt>'+esc(k)+'</dt><dd>'+esc(v)+'</dd>').join('')
  show(s,'<h2>Перенос правил YouTube</h2><p>'+esc(state.Identity)+' · TCP 80, 443 и UDP 443</p><dl>'+fields+'</dl><h3>Новые комментарии</h3>'+(items?'<ul>'+items+'</ul>':'<p>Комментарии уже установлены.</p>')+'<p>Порядок и условия сохранятся. После переноса XGM сможет изменять, удалять и восстанавливать эти правила.</p><div class="actions">'+button('routeApply','Подтвердить перенос','check','primary',s.ID)+button('detail','Назад','','',s.ID)+'</div>')
  return
 }
 const summary=clean?'Очистка списка на MikroTik':'Правила Mangle'
 const lines=(p.Add||[]).map(x=>'<li>Добавить '+esc(x.Fields.protocol.toUpperCase())+' · '+esc(x.Fields['dst-port']||'все порты')+'</li>').concat((p.Remove||[]).map(x=>'<li>Удалить '+esc(x.Value)+'</li>'))
 const scope=p.Scope?'<dl>'+Object.entries(p.Scope).map(([k,v])=>'<dt>'+esc(k)+'</dt><dd>'+esc(v)+'</dd>').join('')+'</dl>':''
 show(s,'<h2>'+summary+'</h2><p>'+esc(state.Identity)+' · '+esc(s.ID)+'</p>'+scope+(lines.length?'<ul>'+lines.join('')+'</ul>':'<p>Изменений на роутере нет.</p>')+
 (clean?'<p>Динамические IP исчезнут по TTL. Локальный сервис останется до отдельного удаления.</p>':'<p>Изменение режима заменит только правила XGM этого списка. Проверьте порты и условия.</p>')+
 '<div class="actions">'+button(clean?'cleanApply':'routeApply',clean?'Очистить список':'Подтвердить режим','check','primary',s.ID)+button('detail','Назад','','',s.ID)+'</div>')
}
async function readRoutes(){
 const cells=[...document.querySelectorAll('[data-route]')]
 if(!cells.length)return
 try{
  const values=await api('routeStatus')
  for(const el of cells){
   const label=values[el.dataset.route]||'Нет правил'
   el.textContent=label
   el.classList.toggle('good',label==='XGM')
  }
 }catch{for(const el of cells)el.textContent='Нет данных'}
}
function serviceClick(b,act,id,s){
 if(act==='newService'){serviceForm();return true}
 if(act==='example'){
  const f=$('#customService'),[name,entries]=serviceExamples[id]
  f.elements.Name.value=name;f.elements.Code.value=id;f.elements.Manual.value=entries;return true
 }
 if(act==='edit'&&s?.Custom){serviceForm(s);return true}
 if(!['adoptPreview','routePreview','routeApply','cleanPreview','cleanApply','removeLocal'].includes(act))return false
 if(act==='removeLocal'&&!confirm('Удалить локальный сервис «'+s.Name+'»?'))return true
 perform(b,async()=>{
  if(act.endsWith('Preview')){
   const p=act==='adoptPreview'?await api('routePreview',id,{Mode:'adopt'}):await api(act,id,{Mode:$('#routeMode')?.value||'off'})
   rulePreview(s,p,act==='cleanPreview');return
  }
  await api(act,id,{Mode:plan?.Mode||'off',Token:plan?.Token||''})
  await reload()
  if(act==='removeLocal')drawer.close()
  else detail(state.Services.find(x=>x.ID===id))
  message('Изменения сохранены')
 })
 return true
}
