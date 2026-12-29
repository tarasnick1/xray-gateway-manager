'use strict'
let gw, samples=[], polling=false
function setGateway(g){gw=g;gw.Nodes??=[];gw.Feeds??=[]}
const selected=()=>gw.Nodes.find(n=>n.ID===gw.Active)
const responded=n=>n.Checked&&!n.Error
const mb=n=>(n/1048576).toLocaleString('ru-RU',{maximumFractionDigits:1})+' МиБ'
const pct=n=>Number(n).toLocaleString('ru-RU',{maximumFractionDigits:1})+' %'
const more=(href,title)=>'<a class="plain btn" href="#'+href+'">'+title+' '+icon('arrow')+'</a>'
const lastTime=t=>new Date(t*1000).toLocaleTimeString('ru-RU')
function overview(){
 return panel('Обзор','Локальный шлюз Xray и ресурсы RouterOS.')+
 '<div id="live">'+dashboard()+'</div>'+
 '<section class="panel lower"><div class="section between"><h2>Последние события</h2>'+more('logs','Весь журнал')+'</div>'+events((state.Events||[]).slice(0,3))+'</section>'
}
function graph(local){
 const data=samples.map(s=>local?s.Local:s.Router?.['cpu-load']??-1).map(Number)
 const max=Math.max(...data)
 const peak=[2,5,10,20,50,100].find(p=>max<=p)??Math.ceil(max/50)*50
 let d='',area='',start='',end=''
 for(const [i,v] of data.entries()){
 if(v<0||!Number.isFinite(v)){if(start)area+=' L'+end+' 100Z';start='';continue}
 const x=590*(samples[i].At-samples[0].At)/Math.max(1,samples.at(-1).At-samples[0].At),y=100-v/peak*100
 d+=(start?' L':' M')+x+' '+y
 area+=(start?'':' M'+x+' 100')+' L'+x+' '+y
 end=x;start='yes'
 }
 if(start)area+=' L'+end+' 100Z'
 const id=local?'localCPU':'routerCPU'
 return '<div class="chart '+(local?'mint':'')+'"><div><small>'+peak+'%</small><small>'+peak/2+'%</small><small>0%</small></div><svg viewBox="0 -3 590 106" preserveAspectRatio="none" aria-hidden="true"><defs><linearGradient id="'+id+'" x2="0" y2="1"><stop stop-color="currentColor" stop-opacity=".30"/><stop offset="1" stop-color="currentColor" stop-opacity=".04"/></linearGradient></defs><path stroke="var(--line)" stroke-dasharray="4 4" fill="none" d="M0 0H590M0 50H590M0 100H590"/><path fill="url(#'+id+')" d="'+area+'"/><path fill="none" stroke="currentColor" stroke-linejoin="round" stroke-width="2" vector-effect="non-scaling-stroke" d="'+d+'"/></svg></div>'
}
function dashboard(){
 const n=selected(),s=samples.at(-1),r=s?.Router,ok=gw.Nodes.filter(responded).length
 const health=gw.Running?'Включён':gw.Testing&&n?'Проверка':n?'Ошибка запуска':'Выключен'
 const stats=(title,value,extra)=>'<div><small>'+title+'</small><strong>'+value+'</strong><small>'+extra+'</small></div>'
 const graphBox=(isLocal,title,sub,cpu,ram,detail)=>'<section class="panel resource"><div class="between"><h2>'+title+'</h2><small>'+esc(sub)+'</small></div><div class="signals">'+stats('Процессор',cpu,isLocal?'100 % = одно ядро':'Общая нагрузка')+stats('Память',ram,isLocal?'Весь контейнер':'Используется')+'</div>'+graph(isLocal)+'<div class="between timeline"><small>'+(samples.length>1?lastTime(samples[0].At):'Сбор данных')+'</small><small>'+(s?lastTime(s.At):'')+'</small></div><div class="machine">'+detail+'</div></section>'
 return '<section class="panel current"><div><div class="row"><b>SOCKS5</b><span class="'+(gw.Running?'good':n?'bad':'muted')+'">● '+health+'</span></div><h2>'+esc(n?.Name||'Сервер не выбран')+'</h2><small>127.0.0.1:10881 · Хост Docker</small></div>'+
 stats('Ответили',ok+' из '+gw.Nodes.length,gw.Batch?'Идёт проверка':'Всего проверено '+gw.Nodes.filter(v=>v.Checked).length)+stats('Тест HTTPS',n&&responded(n)?n.Latency+' мс':'—',n?.Checked?time(n.Checked):'Нет замера')+
 '<a class="btn primary" href="#proxies">'+(n?'Сменить прокси':'Выбрать прокси')+icon('arrow')+'</a></section>'+
 '<div class="telemetry lower">'+graphBox(false,esc(state.Identity||'RouterOS'),r?'RouterOS '+r.version:'Нет связи',r?pct(r['cpu-load']):'—',r?mb(r['total-memory']-r['free-memory']):'—',(s?.CPU||[]).map(c=>'<span>'+esc(c.cpu.toUpperCase())+' <b>'+pct(c.load)+'</b></span><span>IRQ <b>'+pct(c.irq)+'</b></span>').join('')||'Нет данных о ядрах')+
 graphBox(true,'Xray и панель','Docker',s&&s.Local>=0?pct(s.Local):'—',s?.Memory?mb(s.Memory):'—','<span>Получено через SOCKS5 <b>'+mb(gw.Bytes)+'</b></span>')+'</div>'
}
function subscriptions(){
 return panel('Подписки','Обновите список прокси или замените ссылку провайдера.',button('newFeed','Добавить ссылку','plus','primary'))+
 (gw.Feeds.map(f=>'<section class="panel feed"><div class="section between"><div class="row"><div class="tile">'+icon('subscriptions')+'</div><div><h2>'+esc(f.Name)+'</h2><small>'+esc(f.Host)+'/••••••••</small></div></div>'+more('proxies/'+f.ID,'Прокси · '+f.Count)+'</div><div class="section between"><div><small>Обновлено '+time(f.At)+'</small>'+(f.Error?'<span class="bad">'+esc(f.Error)+'</span>':'')+'</div><div class="actions">'+button('feed','Обновить список','refresh','',f.ID)+button('editFeed','Изменить','edit','',f.ID)+button('forget','Удалить','','ghost bad',f.ID)+'</div></div></section>').join('')||'<div class="panel empty">Добавьте ссылку ProtectConnect для загрузки узлов VLESS.</div>')
}
function feedDrawer(f){
 drawer.innerHTML='<div class="head between"><h2 id="dt">'+(f?'Изменить подписку':'Новая подписка')+'</h2>'+button('close','','x','icon')+'</div><form id="feedForm" class="pad" data-id="'+(f?.ID||'')+'"><p>Ссылка ProtectConnect хранится локально. Панель загружает узлы VLESS по HTTPS.</p><label for="feedName">Название</label><input id="feedName" name="Name" required maxlength="80" value="'+esc(f?.Name||'ProtectConnect')+'"><label for="feedURL">Ссылка подписки</label><input type="password" name="URL" id="feedURL" autocomplete="new-password" maxlength="2048" placeholder="'+(f?'Оставьте пустым, чтобы сохранить ссылку':'https://bot.protectconnect.xyz/…')+'" '+(f?'':'required')+'><div class="actions"><button class="primary">Сохранить и обновить</button></div><div id="feedback" class="note" role="status" hidden></div></form>'
 drawer.showModal()
}
function submitFeed(f,fields){
 perform(f.querySelector('button'),async()=>{
 await api('feed',f.dataset.id,{Name:fields.Name.trim(),URL:fields.URL.trim()});drawer.close();f.reset();await reload();message('Список прокси обновлён')
 })
}
function proxyPage(){
 const feed=location.hash.split('/')[1]
 return panel('Прокси','Тест через Xray измеряет время ответа YouTube по HTTPS.',gw.Nodes.length?button('batch','Проверить все','pulse','primary'):'')+
 '<div id="mtDeploy">'+routerDeploy()+'</div><section class="panel"><div id="switcher">'+switcher()+'</div>'+
 (gw.Nodes.length?'<div class="tool"><input id="nodeSearch" type="search" aria-label="Найти прокси" placeholder="Страна, город, сервер…"><select id="provider" aria-label="Подписка"><option value="">Все подписки</option>'+gw.Feeds.map(f=>'<option value="'+f.ID+'" '+(feed===f.ID?'selected':'')+'>'+esc(f.Name)+'</option>').join('')+'</select><select id="availability" aria-label="Статус"><option value="">Все статусы</option><option value="ok">Ответили</option><option value="fail">Ошибка</option><option value="new">Без проверки</option></select><select id="sortNodes" aria-label="Порядок"><option value="">По подписке</option><option value="fast">Сначала быстрые</option><option value="name">По названию</option></select></div><div id="nodes"></div>':'<div class="empty">'+more('subscriptions','Добавить подписку')+'</div>')+'</section>'
}
function switcher(){
 const n=selected(),test=gw.Nodes.find(x=>x.ID===gw.Testing)
 return '<div class="section between"><div><h2>'+(gw.Running?'Активен · '+esc(n?.Name):'Локальный шлюз выключен')+'</h2><p>SOCKS5 · 127.0.0.1:10881 · На хосте Docker</p></div><div class="actions">'+(n?button('stop','Остановить','','ghost'):'')+more('subscriptions','Подписки')+'</div></div>'+
 (test||gw.Batch?'<div class="progress between"><span>'+icon('pulse')+' Проверка '+(test?(gw.Batch?(gw.Nodes.indexOf(test)+1)+' / '+gw.Nodes.length+' · ':'')+esc(test.Name):'…')+'</span>'+(gw.Batch?button('cancel','Прервать','','plain'):'')+'</div>':'')
}
function proxyRows(){
 if(!$('#nodes'))return
 const q=$('#nodeSearch').value.trim().toLowerCase(),provider=$('#provider').value,filter=$('#availability').value
 const nodes=gw.Nodes.filter(n=>(!provider||n.Feed===provider)&&(!filter||filter===(n.Error?'fail':n.Checked?'ok':'new'))&&[n.Name,n.Host,n.Type,n.Security].join(' ').toLowerCase().includes(q))
 const sort=$('#sortNodes').value
 if(sort==='fast')nodes.sort((a,b)=>(responded(a)?a.Latency:Infinity)-(responded(b)?b.Latency:Infinity))
 if(sort==='name')nodes.sort((a,b)=>a.Name.localeCompare(b.Name,'ru'))
 const rows=nodes.map(n=>{
 const active=gw.Running&&n.ID===gw.Active
 const latency=n.ID===gw.Testing?'Проверка…':n.Error?'<span class="bad">'+esc(n.Error)+'</span>':n.Checked?'<span class="good">'+icon('check')+n.Latency+' мс</span>':'Без проверки'
 return '<div class="node'+(active?' selected':'')+'"><div><b>'+esc(n.Name)+'</b><small>'+esc(n.Host)+':'+n.Port+'</small></div><div>'+esc(n.Type.toUpperCase())+'<small>'+esc(n.Security.toUpperCase())+'</small></div><div>'+latency+'<small>'+(n.Checked?time(n.Checked):'')+'</small></div><div class="actions">'+button('test','Тест','pulse','',n.ID)+(active?'<span class="good">'+icon('check')+'Активен</span>':button('switch','Выбрать','','',n.ID))+'</div></div>'
 }).join('')
 $('#nodes').innerHTML='<div class="node legend"><span>Сервер · '+nodes.length+'</span><span>Транспорт</span><span>Тест HTTPS</span><span></span></div>'+(rows||'<div class="empty">Нет подходящих серверов</div>')
 document.querySelectorAll('[data-act="batch"],[data-act="switch"],[data-act="test"],[data-act="stop"]').forEach(b=>b.disabled=!!(gw.Batch||gw.Testing))
}
async function updateGateway(){
 const oldBatch=gw.Batch,prior=gw
 const fresh=await api('gateway')
 if(prior!==gw)return
 setGateway(fresh)
 if(!state)return
 if(oldBatch&&!gw.Batch){state=await api('state');message(state.Events?.[0]?.ID==='gateway'?state.Events[0].Message:'Проверка завершена')}
 if($('#mtDeploy')&&(prior.Active!==gw.Active||prior.Running!==gw.Running||JSON.stringify(prior.Deploy)!==JSON.stringify(gw.Deploy)))$('#mtDeploy').innerHTML=routerDeploy()
 if($('#switcher')&&JSON.stringify({...prior,Bytes:0})!==JSON.stringify({...gw,Bytes:0})){$('#switcher').innerHTML=switcher();proxyRows()}
 if($('#live')){samples=await api('metrics')||[];if($('#live'))$('#live').innerHTML=dashboard()}
}
function handleGateway(b,act,id){
 if(act.startsWith('mt')){deployClick(b,act,id);return true}
 if(['newFeed','editFeed'].includes(act)){feedDrawer(gw.Feeds.find(x=>x.ID===id));return true}
 if(!['feed','test','switch','batch','forget','stop','cancel'].includes(act))return false
 if(act==='forget'&&!confirm('Удалить подписку и все её прокси из панели?'))return true
 perform(b,async()=>{
 try{
 await api(act,id)
 }finally{
 if(state){state=await api('state');await updateGateway();if(!$('#switcher'))render()}
 }
 const n=gw.Nodes.find(x=>x.ID===id)
 message(({feed:'Список прокси обновлён',test:'YouTube ответил за '+n?.Latency+' мс',switch:'Подключён '+n?.Name,batch:'Проверка запущена',cancel:'Проверка остановится после текущего узла',forget:'Подписка удалена',stop:'Локальный шлюз остановлен'})[act])
 })
 return true
}
async function tick(){
 if(state&&gw&&!document.hidden&&!waiting&&!polling&&($('#live')||gw.Batch||gw.Testing||$('#switcher'))){
 polling=true
 try{await updateGateway()}catch(e){message(e.message)}finally{polling=false}
 }
 setTimeout(tick,gw?.Batch||gw?.Testing?1200:5000)
}
setTimeout(tick,2500)

function routerDeploy(){
 const d=gw.Deploy||{}, n=selected()
 const flag=(act,text,on)=>'<div class="between"><span>'+text+'</span><button role="switch" aria-checked="'+!!on+'" aria-label="'+text+'" class="switch" data-act="'+act+'"></button></div>'
 const note=d.Pending?'Проверьте состояние xray-v5. Сохранена резервная копия.':d.Message||'Сначала нажмите «Проверить доступ», затем «Отправить профиль». После отправки можно включить автоматическое обновление.'
 return '<section class="panel mt-deploy"><div class="between"><div><h2>Xray на MikroTik</h2><p>'+esc(state.Identity||'Подключите роутер')+' · xray-v5</p></div><div class="actions">'+button('mtInspect','Проверить доступ','pulse')+(d.Backup?button('mtRestore','Восстановить','','ghost'):'')+(n&&gw.Running&&!d.Pending?button('mtPush','Отправить профиль','','primary',n.ID):'')+'</div></div>'+
 '<div class="mt-info"><div><small>Последняя отправка</small><b>'+esc(d.Name||'Профиль ещё не отправлен')+'</b><small>'+esc(d.Changed?time(d.Changed):'/xray-config/config.json')+'</small></div><div>'+flag('mtFollow','Обновлять при смене сервера',d.Follow)+flag('mtFailover','Выбирать запасной сервер',d.Failover)+'</div></div>'+
 '<p role="status">'+esc(note)+'</p><small>При смене профиля xray-v5 перезапускается. Панель проверяет YouTube со своего хоста каждую минуту. После трёх сбоев выбирает рабочий узел той же подписки.'+(d.Checked?' Проверка '+time(d.Checked)+' · сбоев подряд '+d.Failures:'')+'</small></section>'
}
function deployClick(b,act,id){
 const d=gw.Deploy||{}, enable=act==='mtFollow'?!d.Follow:!d.Failover
 if(enable&&['mtFollow','mtFailover'].includes(act)){
  if(d.Pending){message('Сначала проверьте состояние xray-v5 и резервную копию.');return}
  if(!d.Node||d.Node!==gw.Active||!gw.Running){message('Сначала проверьте доступ и нажмите «Отправить профиль» для активного сервера.');return}
 }
 if(act==='mtPush'&&!confirm('Заменить весь config.json на '+state.Identity+' профилем «'+selected()?.Name+'»? Панель сохранит копию и перезапустит xray-v5. Связь через прокси прервётся.'))return
 if(act==='mtRestore'&&!confirm('Вернуть предыдущий файл, отключить автоматику и перезапустить xray-v5?'))return
 if(enable&&['mtFollow','mtFailover'].includes(act)&&!confirm('Разрешить замену файла и перезапуск xray-v5 при смене профиля? '+(act==='mtFailover'?'Панель также сможет менять сервер самостоятельно.':'Ожидание до минуты.')))return
 perform(b,async()=>{
  try{await api(act,id,{Enable:enable})}
  finally{if(state)await reload()}
  message(gw.Deploy.Message)
 })
}
