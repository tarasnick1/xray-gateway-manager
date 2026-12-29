'use strict'
const $=s=>document.querySelector(s),app=$('#app'),drawer=$('#drawer'),toast=$('#notice')
const escapeHTML=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]))
const esc=escapeHTML
const paths={password:'M5 10h14v11H5zM8 10V7a4 4 0 0 1 8 0v3M12 14v3',overview:'M3 3h7v10H3zM14 3h7v6h-7zM14 13h7v8h-7zM3 17h7v4H3z',proxies:'M3 4h18v6H3zM3 14h18v6H3zM7 7h1M7 17h1',subscriptions:'M10 13a5 5 0 0 0 7 .5l4-4a5 5 0 0 0-7-7l-2 2M14 11a5 5 0 0 0-7-.5l-4 4a5 5 0 0 0 7 7l2-2',pulse:'M2 12h5l3-9 4 18 3-9h5',plus:'M4 12h16M12 4v16',lists:'M8 6h13M8 12h13M8 18h13M3 6h.5M3 12h.5M3 18h.5',domains:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M3 12h18M12 3q-8 9 0 18 8-9 0-18',logs:'M3 11a9 9 0 1 1 2 7M3 5v6h6M12 7v5l3 2',router:'M5 14h14q2 0 2 2v3q0 2-2 2H5q-2 0-2-2v-3q0-2 2-2M6 17.5h.2M10 17.5h.2M6 14V8M3 5q3-3 6 0M12 6h7M12 10h7',refresh:'M3 11a9 9 0 0 1 15-5l3 3m0-6v6h-6M21 13a9 9 0 0 1-15 5l-3-3m0 6v-6h6',logout:'M10 4H4v16h6M9 12h12m-5-5 5 5-5 5',theme:'M20.5 14a9 9 0 0 1-10.6-10.6A9 9 0 1 0 20.5 14Z',arrow:'m9 6 6 6-6 6',check:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0m-13 0 3 3 5-6',x:'m6 6 12 12M6 18 18 6',ip:'M9 3h6v5H9zM3 16h6v5H3zm12 0h6v5h-6zM12 8v4M6 16v-4h12v4',alert:'M12 8v5m0 3v.1M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0',clock:'M21 12a9 9 0 1 1-18 0 9 9 0 1 1 18 0M12 7v5l4 2',sync:'M3 7h18l-4-4m4 14H3l4 4',edit:'M15 5l4 4M4 20l5-1L21 7l-4-4L5 15z'}
function icon(k){return '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="'+paths[k]+'"/></svg>'}
const brand='<div class="brand"><svg class="mark" viewBox="0 0 36 38" aria-hidden="true"><path fill="#3277fb" d="M18 1 34 7v10q0 12-16 20Q2 29 2 17V7Z"/><path fill="#92ceff" d="M18 1 34 7 18 17 2 7Z"/><path stroke="#fff" stroke-width="3.5" stroke-linecap="round" d="m11 12 14 13m0-13L11 25"/></svg>Xray Manager</div>'
let state,service,plan,waiting=false,timer
const pages={overview:'Обзор',proxies:'Прокси',subscriptions:'Подписки',lists:'Списки сервисов',domains:'Домены и IP',logs:'Журнал событий',router:'Подключение',password:'Сменить пароль'}
const domainList=s=>[...new Set([...(s.Current.Entries||[]).filter(x=>!(s.Excluded||[]).includes(x)),...(s.Manual||[])])].sort()
const isIP=x=>/^\d+\.\d+\.\d+\.\d+/.test(x)
const time=t=>t?new Date(t*1000).toLocaleString('ru-RU',{day:'2-digit',month:'short',hour:'2-digit',minute:'2-digit'}):'Нет данных'
const logo=s=>s.Custom?'<span class="logo custom-logo">'+esc(s.Name[0])+'</span>':'<img alt="" class="logo '+s.ID+'" src="/icons/'+(s.ID==='chatgpt'?'openai':s.ID)+'.svg">'
const button=(act,title,ic='',cls='',id='')=>'<button class="'+cls+'" data-act="'+act+'" data-id="'+id+'" '+(!title?'aria-label="'+esc(ic==='arrow'?'Открыть '+id:act==='theme'?'Сменить тему':act==='logout'?'Выйти':'Закрыть')+'"':'')+'>'+(ic?icon(ic):'')+title+'</button>'
const canAuto=s=>'<button role="switch" aria-checked="'+s.Auto+'" aria-label="Автосинхронизация '+esc(s.Name)+'" class="switch" data-act="auto" data-id="'+s.ID+'"></button>'
function message(text){
 const el=drawer.open?$('#feedback'):toast
 el.textContent=text;el.hidden=false
 if(el===toast){clearTimeout(timer);timer=setTimeout(()=>toast.hidden=true,6000)}
}
async function api(Action,ID='',fields={}){
 const r=await fetch('/api',{method:'POST',headers:{'Content-Type':'application/json','X-XGM':'1'},body:JSON.stringify({Action,ID,...fields})})
 const data=await r.json()
 if(!r.ok){if(r.status===401&&Action!=='login'){state=null;drawer.close();login()}throw Error(data.error)}
 return data
}
let accountInfo={}
function login(){
 state=null
 document.title='Вход · Xray Manager'
 const help=accountInfo.First?'Первый вход · admin / admin. Затем задайте свой пароль.':accountInfo.Legacy?'Текущий пароль находится в файле <code>data/admin-password.txt</code> на сервере.':''
 app.innerHTML='<div class="login">'+brand+'<form class="panel" id="login"><h1>Вход в панель</h1><p>Локальная учётная запись администратора</p><label for="username">Логин</label><input id="username" name="User" autocomplete="username" value="admin" required><label for="password">Пароль</label><input id="password" name="Password" type="password" autocomplete="current-password" required><button class="primary">Войти '+icon('arrow')+'</button><small>'+help+'</small></form></div>'
 $('#password').focus()
}
function passwordForm(first){
 return '<form id="passwordForm" class="settings panel" data-first="'+first+'"><h2>'+(first?'Задайте пароль':'Учётная запись admin')+'</h2><p>'+(first?'Для завершения первого входа замените стандартный пароль.':'Пароль используется только для входа в Xray Manager.')+'</p>'+
 '<input hidden autocomplete="username" value="admin">'+
 (first?'':'<label for="oldPass">Текущий пароль</label><input type="password" name="Password" id="oldPass" required autocomplete="current-password">')+
 '<label for="newPass">Новый пароль</label><input type="password" name="NewPassword" id="newPass" autocomplete="new-password" required aria-describedby="passHint"><small id="passHint">От 12 до 128 символов</small>'+
 '<label for="confirmPass">Повторите новый пароль</label><input type="password" id="confirmPass" autocomplete="new-password" required>'+
 '<div id="passError" role="alert" hidden></div><button class="primary">Сохранить пароль</button><small>После сохранения все сеансы завершатся. Войдите с новым паролем.</small></form>'
}
async function enter(){
 accountInfo=await api('auth')
 if(!accountInfo.SignedIn){login();return}
 if(accountInfo.First){
  state=null
  document.title='Первый вход · Xray Manager'
  app.innerHTML='<div class="login">'+brand+passwordForm(true)+'</div>'
  $('#newPass').focus()
  return
 }
 await reload()
}
function submitPassword(form,fields){
 const problem=$('#passError')
 const showError=text=>{problem.textContent=text;problem.hidden=false}
 problem.hidden=true
 if([...fields.NewPassword.trim()].length<12||[...fields.NewPassword].length>128){showError('Пароль должен содержать от 12 до 128 символов');$('#newPass').focus();return}
 if(fields.NewPassword!==$('#confirmPass').value){showError('Пароли не совпадают');$('#confirmPass').focus();return}
 if(form.dataset.first==='true')fields.Password='admin'
 perform(form.querySelector('button'),async()=>{
  try{await api('changePassword','',fields)}
  catch(e){if(problem.isConnected){showError(e.message);return}throw e}
  form.reset()
  accountInfo={}
  history.replaceState(null,'','#overview')
  login()
  message('Пароль изменён. Войдите с новым паролем.')
 })
}
async function reload(){const data=await Promise.all([api('state'),api('gateway'),api('metrics')]);state=data[0];setGateway(data[1]);samples=data[2]||[];render()}
function events(list){
 return list.map(e=>'<div class="event '+(e.Failed?'err':'')+'"><span class="row">'+icon(e.Failed?'alert':'check')+'<b>'+esc(state.Services.find(s=>s.ID===e.ID)?.Name||(e.ID==='gateway'?'Xray':'RouterOS'))+'</b></span><span>'+esc(e.Message)+'</span><time>'+time(e.At)+'</time></div>').join('')||'<p class="empty">Событий пока нет</p>'
}
function panel(title,subtitle,right=''){return '<div class="between heading"><div><h1>'+title+'</h1><p>'+subtitle+'</p></div>'+right+'</div>'}
function lists(){
 const list=state.Services,entries=list.flatMap(domainList),ips=entries.filter(isIP).length
 const live=new Set(list.flatMap(s=>s.Live||[])).size;const nums=[['lists',list.length,'Сервисов'],['domains',entries.length-ips,'Доменов'],['ip',live,'IP из DNS'],['sync',list.filter(s=>s.Auto).length+' из '+list.length,'Автосинхронизация']]
 return panel(pages.lists,'Списки адресов и правила проксирования IPv4.','<div class="actions">'+button('refresh','Обновить все','refresh','','all')+button('newService','Добавить сервис','','primary')+'</div>')+
 '<section class="panel summary">'+nums.map(([ic,n,l])=>'<div class="numbers"><div class="tile">'+icon(ic)+'</div><div><b>'+n+'</b><small>'+l+'</small></div></div>').join('')+'</section>'+
 '<section class="panel"><div class="between section"><h2>Сервисы</h2><a class="plain btn" href="#domains">Все записи '+icon('arrow')+'</a></div><table><thead><tr><th>Сервис</th><th>Домены</th><th>IP из DNS</th><th>Подсети / IP</th><th>Последняя отправка</th><th>Авто</th><th>Прокси</th></tr></thead><tbody>'+
 list.map(s=>{
 const all=domainList(s),ip=all.filter(isIP).length
 return '<tr><td><button data-act="detail" data-id="'+s.ID+'" class="svc">'+logo(s)+'<span>'+esc(s.Name)+'<small><code>'+s.ID+'</code></small></span></button></td><td>'+ (s.Current.At?all.length-ip:'—')+'</td><td>'+(s.Observed?s.Live?.length||0:'—')+'</td><td>'+(ip||'—')+'</td><td>'+(s.Error?'<span class="bad">'+icon('alert')+'Ошибка</span>':s.Applied?'<span class="good">'+icon('check')+time(s.Applied)+'</span>':'<span class="muted">Нет отправок</span>')+'</td><td>'+canAuto(s)+'</td><td>'+'<button class="route-state plain" data-act="detail" data-route="'+s.ID+'" data-id="'+s.ID+'">Проверка…</button>'+'</td></tr>'
 }).join('')+'</tbody></table><div class="foot row">'+icon('clock')+'«Авто» сверяет списки и восстанавливает ранее включённые правила XGM на '+esc(state.Identity||'RouterOS')+' раз в 24 часа.</div></section>'+
 '<section class="panel lower"><div class="section between"><h2>Последние события</h2><a class="plain btn" href="#logs">Весь журнал '+icon('arrow')+'</a></div>'+events((state.Events||[]).slice(0,3))+'</section>'
}
function domains(){
 return panel(pages.domains,'Снимок динамических IP из RouterOS и записи из источников.',button('dns','Обновить IP','refresh','primary','all'))+'<section class="panel"><div class="tool"><input id="query" aria-label="Поиск" placeholder="Поиск домена или IP…"><select id="service" aria-label="Сервис"><option value="">Все сервисы</option>'+state.Services.map(s=>'<option value="'+s.ID+'">'+esc(s.Name)+'</option>').join('')+'</select><select id="type" aria-label="Тип записи"><option value="">Все типы</option><option>Домен</option><option>IPv4 / CIDR</option><option>DNS RouterOS</option><option>Вручную</option><option>Исключено</option></select></div><div id="entries"></div></section>'
}
function filter(){
 const a=[],q=$('#query').value.toLowerCase(),svc=$('#service').value,type=$('#type').value
 for(const s of state.Services){
 if(svc&&svc!==s.ID)continue
 for(const v of new Set([...(s.Current.Entries||[]),...(s.Manual||[]),...(s.Excluded||[])])){
 const kind=s.Excluded?.includes(v)?'Исключено':s.Manual?.includes(v)?'Вручную':isIP(v)?'IPv4 / CIDR':'Домен'
 a.push([s,v,kind])}
 for(const v of s.Live||[])a.push([s,v,'DNS RouterOS'])
 }
 const rows=a.filter(([s,v,k])=>(!type||type===k)&&v.includes(q))
 $('#entries').innerHTML='<div class="foot between"><span>Записей: '+rows.length+'</span>'+(svc?button('edit','Изменить список','edit','plain',svc):'')+'</div>'+ (rows.map(([s,v,k])=>'<div class="entry"><code>'+esc(v)+'</code><button class="plain" data-act="detail" data-id="'+s.ID+'">'+esc(s.Name)+'</button><small>'+k+'</small></div>').join('')||'<p class="empty">Нет подходящих записей</p>')
}
function router(){
 const r=state.Router
 return panel('Подключение','Доступ к RouterOS по HTTPS REST API.')+'<form id="router" class="settings panel"><h2>'+esc(state.Identity||'MikroTik')+'</h2><p>При смене подключения автоматическая отправка выключится для всех сервисов.</p><label for="url">Адрес RouterOS</label><input id="url" type="url" name="URL" required placeholder="https://192.168.88.1" value="'+esc(r.URL)+'"><label for="user">Пользователь REST</label><input id="user" name="User" required autocomplete="username" value="'+esc(r.User)+'"><label for="secret">Пароль RouterOS</label><input type="password" name="Password" id="secret" autocomplete="new-password" placeholder="Без изменений"><label for="pin">Отпечаток сертификата SHA-256</label><input id="pin" name="Pin" value="'+esc(r.Pin)+'"><p>Для локального сертификата скопируйте отпечаток из WinBox. Без него используется системная проверка TLS.</p><button class="primary">Проверить и сохранить</button></form>'
}
function render(){
 if(!state)return
 const tab=location.hash.slice(1).split('/')[0],page=Object.hasOwn(pages,tab)?tab:'overview'
 document.title=pages[page]+' · Xray Manager'
 app.innerHTML='<div class="shell"><aside>'+brand+'<nav><div class="cap">Управление</div>'+Object.entries(pages).filter(([id])=>id!=='password').map(([id,t])=>'<a class="'+(id===page?'active':'')+'" href="#'+id+'">'+icon(id)+t+'</a>').join('')+'</nav><div class="account"><a class="accountLink '+(page==='password'?'active':'')+'" href="#password" title="Сменить пароль" aria-label="Сменить пароль"><span class="avatar">'+icon('password')+'</span><span><b>admin</b><small>Сменить пароль</small></span></a>'+button('logout','','logout','icon')+'</div></aside><div><header class="topbar"><div class="row crumb">Управление '+icon('arrow')+'<b>'+pages[page]+'</b></div><div class="row"><span class="identity">'+icon('router')+esc(state.Identity||'Нет подключения')+'</span>'+(state.Identity==='XGM-Lab'?'<span class="lab">Тестовый CHR</span>':'')+button('theme','','theme','icon')+'</div></header><main>'+(page==='password'?panel('Сменить пароль','Доступ к локальной панели.')+passwordForm(false):page==='overview'?overview():page==='proxies'?proxyPage():page==='subscriptions'?subscriptions():page==='lists'?lists():page==='domains'?domains():page==='router'?router():panel('Журнал событий','Последние 100 операций панели.')+'<section class="panel">'+events(state.Events||[])+'</section>')+'</main></div></div>'
 const nav=$('nav'),active=nav.querySelector('.active')
 if(active&&nav.scrollWidth>nav.clientWidth)nav.scrollLeft=active.offsetLeft-nav.offsetLeft-(nav.clientWidth-active.offsetWidth)/2
 if(page==='proxies')proxyRows()
 if(page==='lists')readRoutes()
 if(page==='domains'){$('#service').value=location.hash.split('/')[1]||'';filter()}
}
function show(s,content){
 service=s.ID
 drawer.innerHTML='<div class="head between"><div class="row">'+logo(s)+'<h2 id="dt">'+esc(s.Name)+'</h2></div>'+button('close','','x','icon')+'</div><div class="pad">'+content+'<div id="feedback" class="note" role="status" hidden></div></div>'
 if(!drawer.open)drawer.showModal()
 drawer.scrollTop=0
}
function detail(s){
 const src='https://github.com/v2fly/domain-list-community/blob/master/data/'+(s.ID==='chatgpt'?'openai':s.ID)
 show(s,'<dl><dt>Список RouterOS</dt><dd><code>'+s.ID+'</code></dd><dt>Загружено</dt><dd>'+time(s.Current.At)+'</dd><dt>Отправлено</dt><dd>'+time(s.Applied)+'</dd><dt>Динамические IP</dt><dd>'+(s.Observed?s.Live?.length||0:'—')+'</dd><dt>Снимок DNS</dt><dd>'+time(s.Observed)+'</dd><dt>Записей пропущено</dt><dd>'+s.Current.Skipped+'</dd></dl><div class="row between section">Автосинхронизация '+canAuto(s)+'</div><div class="actions">'+button('preview','Сравнить с RouterOS','sync','primary',s.ID)+button('refresh','Обновить','refresh','',s.ID)+'</div><div class="actions"><a class="btn" href="#domains/'+s.ID+'">Все записи</a>'+button('edit','Редактировать','edit','',s.ID)+'</div>'+(s.Error?'<div class="note errors">'+esc(s.Error)+'</div>':'')+routeEditor(s)+(s.Custom?'<h3>Ручной список</h3><p>Внешние источники не загружаются.</p><div class="actions">'+(s.Published?button('cleanPreview','Очистить на роутере','','',s.ID):button('removeLocal','Удалить сервис','','',s.ID))+'</div>':'<h3>Источники</h3><a href="'+src+'" target="_blank" rel="noopener">v2fly / domain-list-community ↗</a>'+(s.ID==='telegram'?'<br><a target="_blank" rel="noopener" href="https://core.telegram.org/resources/cidr.txt">Telegram CIDR ↗</a>':'')+'<div class="note">DNS-записи FWD добавляют IP в список при запросах клиентов. Пропускаются реклама, телеметрия, IPv6 и неподдерживаемые шаблоны. Для Instagram и WhatsApp выбран ограниченный набор основных доменов.</div>')+(s.Previous?'<div class="actions">'+button('rollback','Вернуть снимок от '+time(s.Previous.At),'logs','',s.ID)+'</div>':''))
}
function edit(s){show(s,'<form id="edit"><h2>Домены и IP</h2><p>Одна запись в строке. Домен включает поддомены. Для точного совпадения добавьте full: перед именем.</p><label for="manual">Добавить вручную</label><textarea id="manual" name="Manual" rows="6" placeholder="example.org&#10;full:api.example.org">'+esc((s.Manual||[]).join('\n'))+'</textarea><label for="excluded">Исключить из источника</label><textarea id="excluded" name="Excluded" rows="5">'+esc((s.Excluded||[]).join('\n'))+'</textarea><p>После сохранения автосинхронизация приостановится до проверки изменений.</p><div class="actions"><button class="primary">Сохранить локально</button></div></form>')}
function preview(s,p){
 plan=p
 const diff=(p.Add?.length||0)+(p.Remove?.length||0)
 const group=(title,arr)=>!arr?.length?'':'<details open><summary>'+title+' · '+arr.length+'</summary><div class="changes">'+arr.map(x=>'<code>'+esc(x.Value||x)+'</code>').join('')+'</div></details>'
 show(s,'<h2>Сверка с '+esc(state.Identity)+'</h2><p>Совпадений в панели — '+p.Matched+'. Динамических IP на роутере — '+(p.Live?.length||0)+'.</p><div class="actions">'+button('apply',diff?'Применить изменения':'Подтвердить синхронизацию','check','primary',s.ID)+'</div>'+group('Добавить или изменить',p.Add)+group('Удалить записи панели',p.Remove)+group('Сохранить записи вне панели',p.Protected)+'<div class="note">Меняются только DNS Static и Firewall Address Lists. Панель не перезаписывает записи WinBox и не меняет правила маршрутизации.</div>')
}
async function perform(btn,fn){
 if(waiting)return
 waiting=true
 const html=btn.innerHTML
 btn.disabled=true;btn.setAttribute('aria-busy','true')
 if(!btn.matches('.switch,.icon'))btn.textContent='Выполняется…'
 try{await fn()}catch(e){if(state && btn.dataset.act==='refresh')await reload().catch(()=>{});message(e.message)}finally{btn.innerHTML=html;btn.disabled=false;btn.removeAttribute('aria-busy');waiting=false}
}
document.addEventListener('click',e=>{
 const b=e.target.closest('[data-act]')
 if(!b)return
 const act=b.dataset.act,id=b.dataset.id,s=state?.Services.find(x=>x.ID===id)
 if(act==='close'){drawer.close();return}
 if(act==='theme'){localStorage.theme=document.documentElement.classList.toggle('dark')?'dark':'light';return}
 if(serviceClick(b,act,id,s)){e.preventDefault();return}
 if(handleGateway(b,act,id))return
 if(act==='detail'){detail(s);return}
 if(act==='edit'){edit(s);return}
 perform(b,async()=>{
 if(act==='logout'){await api(act);state=null;login();return}
 if(act==='auto'&&!s.Auto&&s.Applied===0){preview(s,await api('preview',id));return}
 const data=await api(act,id,act==='auto'?{Enable:!s.Auto}:act==='apply'?{Token:plan.Token}:{})
 await reload()
 const updated=state.Services.find(x=>x.ID===id)
 if(act==='preview'){preview(updated,data);return}
 if(drawer.open&&updated)detail(updated)
 message(({dns:'IP из DNS обновлены',refresh:'Обновление завершено',apply:'Список сверен с RouterOS',auto:'Расписание сохранено',rollback:'Предыдущий снимок восстановлен'})[act]||'Готово')
 })
})
document.addEventListener('submit',e=>{
 e.preventDefault();const f=e.target,fields=Object.fromEntries(new FormData(f))
 if(f.id==='passwordForm'){submitPassword(f,fields);return}
 if(f.id==='login'){perform(f.querySelector('button'),async()=>{await api('login','',fields);f.reset();await enter()});return}
 if(f.id==='customService'){perform(f.querySelector('.primary'),()=>saveCustom(f,fields));return}
 if(f.id==='feedForm'){submitFeed(f,fields);return}
 perform(f.querySelector('button'),async()=>{
 await api(({router:'connect',edit:'edit'})[f.id],f.id==='edit'?service:'',fields)
 await reload()
 if(f.id==='edit')detail(state.Services.find(x=>x.ID===service))
 message('Сохранено')
 })
})
document.addEventListener('input',e=>{if(['nodeSearch','provider','availability','sortNodes'].includes(e.target.id))proxyRows();if(['query','service','type'].includes(e.target.id))filter()})
window.addEventListener('hashchange',()=>{drawer.close();render();window.scrollTo(0,0)})
document.documentElement.classList.toggle('dark',localStorage.theme==='dark')
enter().catch(e=>message(e.message))
