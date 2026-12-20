(() => {
const $ = id => document.getElementById(id)
const api = window.go.main.App
const view = $('view')
const paths = {
  home:'M3 4h7v7H3z M14 4h7v5h-7z M3 15h7v5H3z M14 13h7v7h-7z',
  clean:'M10 3c0 6-2 8-8 9 6 1 8 3 8 9 1-6 3-8 9-9-6-1-8-3-9-9Z M19 2v5 M16.5 4.5h5 M19 17v4 M17 19h4',
  apps:'M4 5h16v15H4z M4 9h16 M8 5V3 M16 5V3 M9 13l6 4 M15 13l-6 4',
  disk:'M21 12A9 9 0 1 1 12 3v9z M16 3a9 9 0 0 1 5 5h-5z',
  diag:'M2 12h5l3-9 4 18 3-9h5',
  settings:'M3 6h5 M12 6h9 M3 17h10 M17 17h4 M8 6a2 2 0 1 0 4 0 2 2 0 1 0-4 0 M13 17a2 2 0 1 0 4 0 2 2 0 1 0-4 0',
  mac:'M4 5h16v12H4z M2 20h20',
  drive:'M3 13l3-8h12l3 8v6H3z M3 13h18 M16 16h1',
  cpu:'M5 5h14v14H5z M9 9h6v6H9z M9 2v3 M15 2v3 M9 19v3 M15 19v3 M2 9h3 M2 15h3 M19 9h3 M19 15h3',
  ram:'M3 6h18v11H3z M7 10v3 M12 10v3 M17 10v3 M6 17v2 M10 17v2 M14 17v2 M18 17v2',
  heat:'M14 13V5a3 3 0 0 0-6 0v8a5 5 0 1 0 6 0Z M11 9v9 M17 6h3 M17 10h2',
  power:'M2 7h17v10H2z M22 10v4 M5 10v4 M8 10v4 M11 10v4',
  folder:'M3 5h7l2 3h9v12H3z',
  arrow:'M4 12h15 M13 6l6 6-6 6',
  trash:'M3 6h18 M6 6l1 15h10l1-15 M9 6V3h6v3 M10 10v7 M14 10v7',
  back:'M20 12H5 M11 6l-6 6 6 6',
  file:'M6 3h8l5 5v13H6z M14 3v6h5',
}
function icon(name) {
  return `<svg aria-hidden="true" viewBox="0 0 24 24"><path d="${paths[name]}"/></svg>`
}
function escapeHTML(s) {
  return String(s).replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('>','&gt;').replaceAll('"','&quot;').replaceAll("'",'&#39;')
}
let timeout
function toast(message) {
  clearTimeout(timeout)
  $('notice').textContent=String(message)
  $('notice').hidden=false
  timeout=setTimeout(()=>$('notice').hidden=true,4800)
}
window.addEventListener('unhandledrejection', event=>toast(event.reason))
function busy(message) {
  view.innerHTML=`<div class="card empty"><div class="busy"></div>${message}</div>`
}

let prefs, page, generation=0, metrics, applying=false
const selectedSources=new Set()
const t=(ru,en)=>prefs?.English?en:ru
const locale=()=>t('ru-RU','en-US')
const number=n=>n.toLocaleString(locale(),{maximumFractionDigits:1})
function size(n,base=1000){
  const units=t(['Б','КБ','МБ','ГБ','ТБ','ПБ'],['B','KB','MB','GB','TB','PB'])
  let i=0
  while(Math.abs(n)>=base && i<units.length-1){n/=base;i++}
  return number(n)+' '+units[i]
}
const messages={
  'В норме':'Normal','Повышенная':'Elevated','Высокая':'High','Критическая':'Critical','Повышенное':'Elevated','Критическое':'Critical',
  'Музыка':'Music','Карты':'Maps','Подкасты':'Podcasts','Яндекс Браузер':'Yandex Browser',
  'Индексы':'Indexes','Кеш интерфейса':'Rendering cache','HTTP-кеш':'HTTP cache','Сетевой кеш':'Network cache',
  'Временные сетевые данные':'Temporary network data','Кеш сборки или загрузок':'Build or download cache',
  'Кеш сборки':'Build cache','Кеш модулей':'Module cache','Кеш загрузок':'Download cache','Кеш приложения':'Application cache',
  'Кеш анализа медиа':'Media analysis cache','Журнал старше 30 дней':'Log older than 30 days',
  'Пакет приложения':'Application bundle','Кеш ·':'Cache ·','Журнал ·':'Log ·','в исключениях':'excluded',
  'подходящий кеш не найден':'no matching cache found','Закройте приложение и повторите поиск':'Quit the app and scan again',
  'Есть системные компоненты. Используйте деинсталлятор разработчика.':'System components detected. Use the vendor’s uninstaller.',
  'Найдена другая копия с тем же идентификатором. Общие файлы сохранены.':'Another copy was found. Shared files are protected.',
  'Не удалось прочитать исключения. Очистка отключена.':'Cannot read exclusions. Cleanup disabled.',
  'повторите поиск и выбор файлов':'Scan again and select files','файл изменился или недоступен':'File changed or is unavailable',
  'приложение запущено':'App running','приложение недоступно':'App unavailable','Список процессов недоступен':'Process list unavailable',
  'изменился идентификатор приложения':'Application ID changed','недопустимый выбор':'Invalid selection','выберите приложение':'Select an application',
  'путь содержит ссылку или некорректное имя':'Symlink or invalid path','вложенный том':'Nested volume',
  'ссылка, специальный файл или другой владелец':'Link, special file or different owner',
  'установка изменилась, повторите проверку':'Installation changed. Scan again.',
  'некорректный путь':'Invalid path','Не удалось переместить в Корзину':'Could not move to Trash'
}
function local(value){
  const text=String(value)
  if(text==='stop_unavailable')return t('Процесс изменился или защищён','The process changed or is protected')
  if(text==='quit_denied')return t('Запрос отклонён приложением','The app declined the quit request')
  if(text==='scan_busy')return t('Анализ уже выполняется','A scan is already running')
  if(!prefs?.English)return text
  if(messages[text])return messages[text]
  return text.replace(/[^/]+$/u,tail=>Object.keys(messages).reduce((s,key)=>s.replace(key,messages[key]),tail))
}
function notes(messages,open=false){
  if(!messages?.length)return ''
  return `<details ${open?'open':''}><summary>${t('Пропущено','Skipped')} · ${messages.length}</summary>${messages.map(m=>`<p>${escapeHTML(local(m))}</p>`).join('')}</details>`
}
const iconCache=new Map()
async function loadIcons(root){
  for(const img of root.querySelectorAll('img[data-icon]')){
    if(!img.isConnected||img.hasAttribute("src"))continue
    const path=img.dataset.icon
    if(!iconCache.has(path))iconCache.set(path,api.AppIcon(path).catch(()=>''))
    const image=await iconCache.get(path)
    if(image)img.src='data:image/png;base64,'+image
  }
}
function appImage(path){
  return path?`<img class="appicon" alt="" data-icon="${escapeHTML(path)}">`:`<span class="icon">${icon('cpu')}</span>`
}
function bindReveal(rows,root=view){
  root.querySelectorAll('[data-reveal]').forEach(button=>{
    button.onclick=()=>api.Reveal(rows[button.dataset.reveal].Path)
  })
}
function updateLabels(){
  document.documentElement.lang=t('ru','en')
  document.documentElement.dataset.theme=prefs.Theme
  document.documentElement.classList.toggle('glass',prefs.Glass)
  const pages={home:t('Обзор','Overview'),clean:t('Очистка','Cleanup'),apps:t('Приложения','Applications'),disk:t('Анализ диска','Disk usage'),diag:t('Оптимизация','Optimization'),settings:t('Настройки','Settings')}
  $('nav').replaceChildren()
  for(const [key,label] of Object.entries(pages)){
    const button=key==='settings'?$('settings'):document.createElement('button')
    button.innerHTML=icon(key)+label
    button.dataset.key=key
    button.onclick=()=>navigate(key)
    if(key!=='settings') $('nav').append(button)
    button.classList.toggle('active',page===key)
  }
  $('heading').textContent=pages[page]||''
}
function navigate(key){
  if(applying)return
  if(page==='disk'&&scanning) api.CancelDisk()
  page=key
  generation++
  updateLabels()
  $('context').textContent=''
  document.querySelector('main').scrollTop=0
  const render={home,clean,apps,disk,diag,settings}[key]
  Promise.resolve(render()).catch(error=>{
    if(page===key)view.innerHTML=`<div class="card empty">${escapeHTML(local(error))}</div>`
  })
}
function confirmAction(title,text,button,contents,run){
  $('confirmTitle').textContent=title
  $('confirmText').textContent=text
  $('confirmFiles').innerHTML=contents
  $('cancel').textContent=t('Отмена','Cancel')
  $('accept').textContent=button
  $('cancel').onclick=()=>$('confirm').close()
  $('accept').onclick=async()=>{
    $('confirm').close()
    try{await run()}catch(error){toast(local(error))}
  }
  $('confirm').showModal()
}
const metricNames=()=>({
  cpu:t('Процессор','CPU'),ram:t('Память','Memory'),
  heat:metrics?.Sensor.startsWith('PMU')?t('Датчик PMU','PMU sensor'):t('Температура CPU','CPU temperature'),
  power:t('Аккумулятор','Battery'),disk:t('Свободное место','Free space')
})
const accents={cpu:'#477df9',ram:'#9565f5',heat:'#ec8c48',power:'#16ad87',disk:'#31a6cc'}
const pointKey={cpu:'CPU',ram:'RAM',heat:'Heat',power:'Power',disk:'Disk'}
let samples=[],detail='',taskMetric='CPU',range=300,sortKey='CPU',direction=-1,processRows=[],processLog=new Map(),focusTask='',showAll=false
function taskID(row){return row.PID+'-'+row.Started}
// Grow histories on demand. Typed columns keep the cost bounded even on
// machines running hundreds of processes.
const taskColumns=['CPU','Memory','Read','Write','Threads']
class TaskHistory{
  constructor(){
    this.buffer=new Float64Array(30*6)
    this.count=0
    this.next=0
  }
  push(row,time){
    if(this.count===this.buffer.length/6&&this.count<1800){
      const larger=new Float64Array(Math.min(1800,this.count*2)*6)
      larger.set(this.buffer)
      this.buffer=larger
      this.next=this.count
    }
    const offset=this.next*6
    this.buffer[offset]=time
    taskColumns.forEach((key,i)=>this.buffer[offset+i+1]=row[key])
    const capacity=this.buffer.length/6
    this.next=(this.next+1)%capacity
    this.count=Math.min(this.count+1,capacity)
  }
  points(from,key){
    const column=taskColumns.indexOf(key)+1
    const scale=key==='Memory'?1048576:key==='Read'||key==='Write'?1024:1
    const points=[]
    for(let i=0;i<this.count;i++){
      const index=(this.next+this.buffer.length/6-this.count+i)*6%this.buffer.length
      if(this.buffer[index]>=from)points.push({time:this.buffer[index],value:this.buffer[index+column]/scale})
    }
    return points
  }
}
function metricData(m){
  const charge=m.Charging?t('Заряжается','Charging'):m.External?t('От сети','AC power'):t('От батареи','On battery')
  return {
    cpu:[m.CPU<0?'—':number(m.CPU)+'%',m.Cores+' '+t('логических ядер','logical cores')],
    ram:[size(m.Used,1024)+' / '+size(m.RAM,1024),t('Давление','Pressure')+' · '+local(m.Pressure||'—')+' · Swap '+size(m.Swap,1024)],
    heat:[m.Temperature?number(m.Temperature)+' °C':'—',(m.Sensor||t('Нет датчика','No sensor'))+' · '+local(m.Thermal)],
    power:[m.Battery<0?'—':m.Battery+'%',m.Battery<0?t('От сети','AC power'):charge+(m.Cycles>=0?' · '+t('Циклы','Cycles')+' '+m.Cycles:'')],
    disk:[size(m.Free),size(m.Disk-m.Free)+' / '+size(m.Disk)]
  }
}
function metricCard(key){
  return `<button class="card metric" data-detail="${key}" style="--accent:${accents[key]}">
    <h3><span class="icon">${icon(key)}</span>${metricNames()[key]}</h3>
    <canvas id="chart-${key}"></canvas><b id="${key}">—</b><div class="sub" id="${key}Sub"></div>
  </button>`
}
function drawGraph(canvas,points,color,unit,large=false){
  if(!canvas)return
  const w=canvas.clientWidth,h=canvas.clientHeight,scale=window.devicePixelRatio||1
  canvas.width=w*scale
  canvas.height=h*scale
  const ctx=canvas.getContext('2d')
  ctx.scale(scale,scale)
  const data=points.filter(p=>Number.isFinite(p.value)&&p.value>=0)
  if(!data.length)return
  const first=data[0].time,last=data.at(-1).time
  const left=large?65:3,right=w-(large?16:4),top=large?13:4,bottom=h-(large?28:4)
  const maximum=Math.max(1,...data.map(p=>p.value))
  const limit=unit==='%'?Math.max(100,Math.ceil(maximum/10)*10):Math.ceil(maximum*1.12)
  const x=time=>left+(right-left)*(time-first)/Math.max(1,last-first)
  const y=value=>bottom-(bottom-top)*value/limit
  if(large){
    ctx.font='11px -apple-system, sans-serif'
    ctx.fillStyle=getComputedStyle(document.body).getPropertyValue('--muted')
    ctx.strokeStyle=getComputedStyle(document.body).getPropertyValue('--line')
    for(let i=0;i<5;i++){
      const v=limit*i/4
      ctx.fillText(number(v)+unit,0,y(v)+4)
      ctx.beginPath();ctx.moveTo(left,y(v));ctx.lineTo(right,y(v));ctx.stroke()
    }
    const marks=last-first>=4000?4:1
    for(let i=0;i<=marks;i++){
      if(i&&first===last)break
      const time=first+(last-first)*i/marks
      ctx.textAlign=i===marks?'right':i===0?'left':'center'
      ctx.fillText(new Date(time).toLocaleTimeString(locale(),{hour12:false}),x(time),h-4)
    }
    canvas.onmousemove=event=>{
      const target=first+(last-first)*(event.offsetX-left)/(right-left)
      const point=data.reduce((best,p)=>Math.abs(p.time-target)<Math.abs(best.time-target)?p:best)
      canvas.title=new Date(point.time).toLocaleTimeString(locale())+' · '+number(point.value)+unit
    }
  }
  ctx.lineWidth=2
  ctx.lineJoin='round'
  ctx.strokeStyle=color
  ctx.beginPath()
  data.forEach((v,i)=>{
    if(!i||v.time-data[i-1].time>8000)ctx.moveTo(x(v.time),y(v.value))
    else ctx.lineTo(x(v.time),y(v.value))
  })
  ctx.stroke()
  const gradient=ctx.createLinearGradient(0,top,0,bottom)
  gradient.addColorStop(0,color+'40');gradient.addColorStop(1,color+'00')
  ctx.lineTo(x(last),bottom);ctx.lineTo(left,bottom);ctx.closePath()
  ctx.fillStyle=gradient;ctx.fill()
  ctx.beginPath();ctx.arc(x(last),y(data.at(-1).value),2.6,0,Math.PI*2);ctx.fillStyle=color;ctx.fill()
}
function home(){
  detail=''
  focusTask=''
  sortKey='CPU'
  direction=-1
  showAll=false
  view.innerHTML=`<section class="card hero">
    <div><h3>${icon('drive')} ${t('Внутренний диск','Internal disk')}</h3>
    <div class="big" id="free"></div><div class="sub" id="capacity"></div>
    <button id="start">${t('Перейти к очистке','Review cleanup')} ${icon('arrow')}</button></div>
    <button class="dial" data-detail="disk"><b id="usedPercent"></b><small>${t('занято','used')}</small></button>
    </section>
    <div class="section"><h2>${t('Состояние Mac','Mac status')}</h2><span class="sub" id="hardware"></span></div>
    <section class="grid">${['cpu','ram','heat','power'].map(metricCard).join('')}</section>${taskPanel()}`
  $('start').onclick=()=>navigate('clean')
  view.querySelectorAll('[data-detail]').forEach(b=>b.onclick=()=>showDetail(b.dataset.detail))
  bindTasks()
  draw()
}
function draw(){
  if(page!=='home'||!metrics)return
  if(detail){drawDetail();return}
  const m=metrics,data=metricData(m)
  const ratio=m.Disk?Math.round((1-m.Free/m.Disk)*100):0
  $('free').textContent=m.Disk?size(m.Free)+' '+t('свободно','free'):'—'
  $('capacity').textContent=t('Занято ','Used ')+size(m.Disk-m.Free)+t(' из ',' of ')+size(m.Disk)
  view.querySelector('.dial').style.setProperty('--part',ratio+'%')
  $('usedPercent').textContent=ratio+'%'
  $('hardware').textContent=[m.Model,m.Chip].join(' · ')
  for(const key of ['cpu','ram','heat','power']){
    $(key).textContent=data[key][0]
    $(key+'Sub').textContent=data[key][1]
    drawGraph($('chart-'+key),samples.slice(-30).map(s=>({time:s.Time,value:s[pointKey[key]]})),accents[key],key==='heat'?'°C':'%')
  }
}
function showDetail(key,task=''){
  detail=key
  focusTask=task
  taskMetric=sortKey==='Memory'||detail==='ram'?'Memory':taskColumns.includes(sortKey)?sortKey:'CPU'
  sortKey=key==='ram'?'Memory':key==='disk'?'Read':'CPU'
  direction=-1
  showAll=true
  document.querySelector('main').scrollTop=0
  view.innerHTML=`<div class="stack"><div><button id="back" class="quiet">${icon('back')} ${t('Обзор','Overview')}</button></div>
    <section class="card"><div class="actions"><h2 class="grow" id="metricTitle"></h2>
      <select id="interval" aria-label="${t('Период','Time range')}">${[60,300,900,3600].map(v=>`<option value="${v}" ${range===v?'selected':''}>${v/60} ${t('мин','min')}</option>`).join('')}</select></div>
    <div id="taskTabs" class="actions"></div>
    <div id="metricValue" class="large"></div><div class="sub" id="metricNote"></div>
    <canvas class="wideChart" id="detailChart"></canvas><div class="sub" id="stats"></div></section></div>${taskPanel()}`
  if(task){
    const labels=['CPU',t('Память','Memory'),t('Чтение','Read'),t('Запись','Write'),t('Потоки','Threads')]
    taskColumns.forEach((key,index)=>{
      const button=document.createElement('button')
      button.textContent=labels[index]
      button.dataset.taskMetric=key
      button.onclick=()=>{taskMetric=key;drawDetail()}
      $('taskTabs').append(button)
    })
  }
  $('back').onclick=home
  $('interval').onchange=()=>{range=+$('interval').value;drawDetail()}
  bindTasks()
  drawDetail()
}
function drawDetail(){
  const m=metrics
  let [value,note]=metricData(m)[detail]
  let title=metricNames()[detail],unit=detail==='heat'?' °C':detail==='disk'?t(' ГБ',' GB'):'%'
  const from=Date.now()-range*1000
  let points=samples.filter(s=>s.Time>=from).map(s=>({time:s.Time,value:s[pointKey[detail]]}))
  if(detail==='heat')note+=t(' · Ниже процессы по загрузке CPU. Датчик общий для устройства.',' · Processes below are ranked by CPU use. Temperature is device-wide.')
  if(detail==='cpu')note+=' · '+m.Chip+' · '+m.System
  if(detail==='ram')note+=' · '+t('Доля занятой памяти','Memory in use')
  if(focusTask){
    const row=processRows.find(r=>taskID(r)===focusTask)
    title=row?row.Name+' · PID '+row.PID:t('Процесс завершён','Process ended')
    const units={CPU:'%',Memory:t(' МБ',' MB'),Read:t(' КБ/с',' KB/s'),Write:t(' КБ/с',' KB/s'),Threads:''}
    unit=units[taskMetric]
    value=row?({CPU:fmtCPU(row.CPU),Memory:size(row.Memory,1024),Read:speed(row.Read),Write:speed(row.Write),Threads:row.Threads})[taskMetric]:'—'
    $('taskTabs').querySelectorAll('button').forEach(button=>{
      button.className=button.dataset.taskMetric===taskMetric?'mini primary':'mini'
    })
    note=row?size(row.Memory,1024)+' · '+row.Threads+t(' потоков',' threads')+' · '+t('Запущен ','Started ')+new Date(row.Started/1000).toLocaleString(locale()):''
    points=processLog.get(focusTask)?.points(from,taskMetric)||[]
  }
  $('metricTitle').textContent=title
  $('metricValue').textContent=value
  $('metricNote').textContent=note
  drawGraph($('detailChart'),points,accents[detail],unit,true)
  const values=points.map(p=>p.value).filter(n=>n>=0)
  $('stats').textContent=values.length?[
    t('Мин. ','Min ')+number(Math.min(...values))+unit,
    t('Среднее ','Mean ')+number(values.reduce((a,b)=>a+b,0)/values.length)+unit,
    t('Макс. ','Max ')+number(Math.max(...values))+unit,
    values.length+t(' замеров',' samples')
  ].join('   ·   '):t('Ожидание данных','Waiting for data')
}

function taskPanel(){
  const columns={Name:t('Процесс','Process'),PID:'PID',CPU:'CPU',Memory:t('Память','Memory'),Read:t('Чтение','Read'),Write:t('Запись','Write'),Threads:t('Потоки','Threads')}
  return `<div class="section"><h2>${t('Диспетчер задач','Task manager')}</h2>
    <input id="taskQuery" type="search" placeholder="${t('Процесс или PID','Process or PID')}"></div>
    <div class="card manager"><div class="tableScroll"><table><thead><tr>
      ${Object.entries(columns).map(([key,title])=>`<th><button data-sort="${key}">${title}<span></span></button></th>`).join('')}<th></th>
    </tr></thead><tbody id="tasks"></tbody></table></div>
    <div class="row"><small class="grow">${t('100% CPU = одно ядро. Память показана по RSS.','100% CPU = one core. Memory shows RSS.')}</small><button class="mini" id="more"></button></div></div>`
}
const fmtCPU=v=>v<0?'—':number(v)+'%'
const speed=v=>v<0?'—':size(v)+t('/с','/s')
function bindTasks(){
  $('taskQuery').oninput=renderTasks
  $('more').onclick=()=>{showAll=!showAll;renderTasks()}
  view.querySelectorAll('[data-sort]').forEach(button=>button.onclick=()=>{
    const k=button.dataset.sort
    direction=k===sortKey?-direction:k==='Name'?1:-1
    sortKey=k
    renderTasks()
  })
  renderTasks()
}
function renderTasks(){
  if(!$('tasks'))return
  const filter=$('taskQuery').value.toLowerCase().trim()
  const rows=processRows.filter(r=>r.Name.toLowerCase().includes(filter)||String(r.PID).includes(filter))
  rows.sort((a,b)=>{
    if(sortKey==='Name')return direction*a.Name.localeCompare(b.Name)
    if((a[sortKey]<0)!==(b[sortKey]<0))return a[sortKey]<0?1:-1
    return direction*(a[sortKey]-b[sortKey])||a.PID-b.PID
  })
  view.querySelectorAll('[data-sort]').forEach(b=>b.lastElementChild.textContent=sortKey===b.dataset.sort?(direction<0?' ↓':' ↑'):'')
  $('more').textContent=showAll?t('Свернуть','Collapse'):t('Все процессы','All processes')+' · '+rows.length
  $('more').hidden=rows.length<=7
  const visible=showAll?rows:rows.slice(0,7)
  const table=$('tasks')
  const existing=new Map([...table.children].map(row=>[row.dataset.id,row]))
  for(const [index,row] of visible.entries()){
    const id=taskID(row)
    let tr=existing.get(id)
    existing.delete(id)
    if(!tr){
      tr=document.createElement('tr')
      tr.dataset.id=id
      tr.innerHTML=`<td><button class="taskname" title="${escapeHTML(row.Name)}">${appImage(row.IconPath)}<span>${escapeHTML(row.Name)}</span></button></td>
        <td>${row.PID}</td><td></td><td></td><td></td><td></td><td></td><td>
        <button class="mini stop" ${row.CanStop?'':'disabled'} title="${row.CanStop?t('Завершить процесс','Quit process'):t('Защищённый процесс','Protected process')}">${row.CanStop?t('Завершить','Quit'):'—'}</button></td>`
      tr.querySelector('.taskname').onclick=()=>showDetail('cpu',id)
      tr.querySelector('.stop').onclick=()=>confirmAction(
        t('Завершить процесс?','Quit process?'),row.Name+' · PID '+row.PID+' · '+t('Сохраните изменения перед выходом.','Save changes before quitting.'),
        t('Завершить','Quit'),'',async()=>{
          await api.StopTask(row.PID,row.Started)
          toast(t('Запрос на завершение отправлен','Quit requested'))
        })
    }
    const cells=[fmtCPU(row.CPU),size(row.Memory,1024),speed(row.Read),speed(row.Write),row.Threads]
    cells.forEach((v,i)=>tr.cells[i+2].textContent=v)
    if(table.children[index]!==tr)table.insertBefore(tr,table.children[index]||null)
  }
  existing.forEach(tr=>tr.remove())
  loadIcons(table)
}
async function clean(){
  const token=generation
  const sources=await api.Sources()
  if(token!==generation)return
  const groups=[...new Set(sources.map(s=>s.Group))]
  view.innerHTML=`<div class="stack">
    <div class="card"><h2>${t('Поиск временных файлов','Scan for temporary files')}</h2>
    <p>${t('Кеши приложений, macOS и инструментов разработки, журналы старше 30 дней. Выберите дополнительные источники ниже.','App, system and build caches, plus logs older than 30 days. Choose additional sources below.')}</p>
    <button class="primary" id="scan">${icon('clean')} ${t('Найти файлы','Scan')}</button></div>
    ${groups.map((group,i)=>`<div class="card"><h2>${i?t('Среды разработки','Development environments'):t('Браузеры','Browsers')}</h2>
    <small>${i?t('Локальная история и проекты сохраняются.','Local history and projects are preserved.'):t('Профили, закладки, пароли и сеансы сохраняются.','Profiles, bookmarks, passwords and sessions are preserved.')}</small>
    <div class="choices">${sources.filter(s=>s.Group===group).map(s=>`<label class="choice"><input type="checkbox" value="${escapeHTML(s.Name)}" ${selectedSources.has(s.Name)?'checked':''}>
      <span>${escapeHTML(local(s.Name))}<small>${escapeHTML(local(s.Detail))}</small></span></label>`).join('')}</div></div>`).join('')}</div>`
  view.querySelectorAll('input').forEach(el=>el.onchange=()=>{
    if(el.checked)selectedSources.add(el.value)
    else selectedSources.delete(el.value)
  })
  $('scan').onclick=scan
}
async function scan(){
  const token=++generation
  busy(t('Проверяем файлы…','Scanning…'))
  try{
    const plan=await api.Scan([...selectedSources])
    if(token!==generation)return
    view.innerHTML=`<div class="actions"><button id="back" class="quiet">${icon('back')} ${t('Источники','Sources')}</button><div class="grow"></div>
      <button id="rescan">${t('Повторить поиск','Rescan')}</button></div><div id="results"></div>`
    $('back').onclick=()=>navigate('clean')
    $('rescan').onclick=scan
    showPlan($('results'),plan,false)
  }catch(e){if(token===generation){navigate('clean');toast(local(e))}}
}
function showPlan(root,plan,uninstall){
  const items=plan.Items||[]
  const canApply=items.length&&(!uninstall||!items[0].Blocked)
  const labels={
    app:t('Приложение','App bundle'),cache:t('Кеши приложений','App caches'),system:t('Кеши macOS','macOS caches'),
    logs:t('Журналы','Logs'),dev:t('Инструменты разработки','Build tools'),ide:t('Среды разработки','Development environments'),
    browser:t('Браузеры','Browsers'),ai:t('ИИ-приложения','AI apps')
  }
  const groups=Object.keys(labels).filter(key=>items.some(row=>row.Group===key))
  const sum=rows=>rows.reduce((n,r)=>n+r.Size,0)
  const locked=items.filter(row=>row.Blocked&&row.Blocked.startsWith('Закройте'))
  const reason=uninstall?t('Настройки, документы и общие контейнеры сохранятся.','Settings, documents and shared containers are preserved.'):t('Найдено ','Found ')+size(sum(items))+' · '+t('Можно выбрать ','Available ')+size(sum(items)-sum(locked))
  root.innerHTML=`<p>${reason}</p>
    ${locked.length?`<p class="warn">${t('Закройте приложения и повторите поиск','Quit running apps and scan again')} · ${size(sum(locked))} · ${escapeHTML([...new Set(locked.map(i=>local(i.Name)))].slice(0,6).join(', '))}</p>`:''}
    ${items.length?`<div class="actions pick"><button class="mini" data-select="all">${t('Все','All')}</button>
      <button class="mini" data-select="none">${t('Снять','None')}</button>
      <button class="mini" data-select="recommended">${t('Рекомендуемые','Recommended')}</button></div>`:''}
    <div class="groups">${groups.map(key=>{
      const rows=items.filter(r=>r.Group===key)
      return `<section class="card group"><div class="row">
        <input type="checkbox" aria-label="${labels[key]}" data-group="${key}">
        <button class="expand grow" aria-expanded="${uninstall}"><span class="icon">${icon(key==='logs'?'file':key==='app'?'apps':'folder')}</span>
        <span class="grow">${labels[key]}<small class="counts"></small></span><b class="amount"></b><span class="chevron">⌄</span></button>
        </div><div class="children" ${uninstall?'':'hidden'}>${rows.map(item=>{
          const i=items.indexOf(item)
          return `<div class="row"><input type="checkbox" aria-label="${escapeHTML(item.Name)}" data-index="${i}"
            ${!item.Blocked&&canApply&&(!item.Optional||uninstall)?'checked':''} ${item.Blocked||!canApply||(uninstall&&i===0)?'disabled':''}>
            <div class="grow"><h3>${escapeHTML(local(item.Name))}</h3>
            <small>${escapeHTML(local(item.Reason))}</small><div class="path">${escapeHTML(item.Path)}</div>
            ${item.Blocked?`<small class="warn">${local(item.Blocked)}</small>`:''}</div>
            <span>${size(item.Size)}</span><button class="mini" title="Finder" data-reveal="${i}">${icon('folder')}</button></div>`
        }).join('')}</div></section>`
    }).join('')}</div>${notes(plan.Notes,!items.length)}
    ${plan.Protected?.length?`<details class="protected"><summary>${t('Связанные данные, которые сохранятся','Related data that will be kept')} · ${plan.Protected.length}</summary>
       ${plan.Protected.map((path,i)=>`<div class="row"><span class="path grow">${escapeHTML(path)}</span><button class="mini" data-protected="${i}">Finder</button></div>`).join('')}</details>`:''}
    <div class="footer"><div class="grow"><b class="selected"></b>
      <small>${t('Место освободится после очистки Корзины','Space is released after emptying Trash')}</small></div>
      ${uninstall?`<button class="dismiss">${t('Отмена','Cancel')}</button>`:''}
      <button class="primary move">${icon('trash')} ${t('В Корзину','Move to Trash')}</button></div>`
  bindReveal(items,root)
  root.querySelectorAll('[data-protected]').forEach(button=>button.onclick=()=>api.Reveal(plan.Protected[button.dataset.protected]))
  if(uninstall)root.querySelector('.dismiss').onclick=()=>$('uninstall').close()
  const boxes=[...root.querySelectorAll('[data-index]')]
  const chosen=()=>boxes.filter(el=>el.checked).map(el=>+el.dataset.index)
  const move=root.querySelector('.move')
  function refresh(){
    const indexes=chosen()
    root.querySelector('.selected').textContent=t('Выбрано ','Selected ')+indexes.length+' · '+size(sum(indexes.map(i=>items[i])))
    move.disabled=!indexes.length
    root.querySelectorAll('.group').forEach(group=>{
      const toggle=group.querySelector('[data-group]')
      const all=[...group.querySelectorAll('[data-index]')]
      const checked=all.filter(el=>el.checked)
      toggle.checked=checked.length>0&&all.every(el=>el.disabled||el.checked)
      toggle.indeterminate=checked.length>0&&!toggle.checked
      toggle.disabled=all.every(el=>el.disabled)
      group.querySelector('.counts').textContent=checked.length+' / '+all.length+t(' выбрано',' selected')
      const total=els=>size(sum(els.map(el=>items[el.dataset.index])))
      group.querySelector('.amount').textContent=total(checked)+' / '+total(all)
    })
  }
  root.querySelectorAll('.expand').forEach(button=>button.onclick=()=>{
    const list=button.closest('.group').querySelector('.children')
    list.hidden=!list.hidden
    button.setAttribute('aria-expanded',String(!list.hidden))
  })
  root.onchange=event=>{
    if(event.target.dataset.group){
      event.target.closest('.group').querySelectorAll('[data-index]:enabled').forEach(el=>el.checked=event.target.checked)
    }
    refresh()
  }
  root.querySelectorAll('[data-select]').forEach(b=>b.onclick=()=>{
    for(const el of boxes)if(!el.disabled)el.checked=b.dataset.select==='all'||b.dataset.select==='recommended'&&!items[el.dataset.index].Optional
    refresh()
  })
  refresh()
  move.onclick=()=>{
    const indexes=chosen()
    const files=indexes.map(i=>items[i])
    confirmAction(t('Переместить в Корзину?','Move to Trash?'),size(sum(files))+' · '+t('Файлы можно восстановить до очистки Корзины.','You can restore these files before emptying Trash.'),
      t('В Корзину','Move to Trash'),files.map(f=>`<p class="path">${escapeHTML(f.Path)}</p>`).join(''),async()=>{
        if(uninstall)$('uninstall').close()
        applying=true
        busy(t('Перемещаем файлы…','Moving files…'))
        try{
          const report=await api.Apply(uninstall?'apps':'clean',plan.ID,indexes)
          view.innerHTML=`<div class="card"><h2>${t('Перемещено в Корзину','Moved to Trash')} · ${size(report.Size)}</h2>
          <p>${t('Изменение свободного места','Free space change')} · ${size(report.Delta)}</p>
          ${report.Moved.map(path=>`<p class="path">${escapeHTML(path)}</p>`).join('')}${notes(report.Failed,true)}
          <div class="actions"><button id="done">${t('Готово','Done')}</button></div></div>`
          $('done').onclick=()=>navigate(page)
        }catch(e){applying=false;navigate(page);throw e}
        finally{applying=false}
      })
  }
}
async function apps(){
  const token=generation
  busy(t('Ищем приложения…','Finding applications…'))
  const rows=await api.Applications()||[]
  if(token!==generation)return
  view.innerHTML=`<div class="stack"><input type="search" id="query" placeholder="${t('Поиск по названию или идентификатору','Search by name or bundle ID')}"><div class="card" id="appList"></div></div>`
  function filter(){
    const term=$('query').value.toLowerCase().trim()
    const shown=rows.filter(app=>(app.Name+' '+app.ID).toLowerCase().includes(term))
    $('appList').innerHTML=shown.map((app,i)=>`<div class="row">${appImage(app.Path)}
      <div class="grow"><h3>${escapeHTML(app.Name)}</h3><small>${escapeHTML(app.ID)}${app.Running?t(' · Запущено',' · Running'):''}</small></div>
      ${app.Helper?`<span class="sub">${t('Системные компоненты','System components')}</span>`:''}
      <button class="mini" title="Finder" data-reveal="${i}">${icon('folder')}</button>
      <button data-app="${i}" class="remove">${icon('trash')} ${t('Удалить','Uninstall')}</button>
    </div>`).join('')||`<div class="empty">${t('Приложения не найдены','No apps found')}</div>`
    bindReveal(shown)
    loadIcons(view)
    view.querySelectorAll('[data-app]').forEach(b=>b.onclick=()=>uninstall(shown[b.dataset.app]))
  }
  $('query').oninput=filter
  filter()
}
async function uninstall(app){
  const modal=$('uninstall')
  modal.innerHTML=`<div class="row">${appImage(app.Path)}<div class="grow"><h2>${escapeHTML(app.Name)}</h2><small>${escapeHTML(app.ID)}</small></div><button class="mini" aria-label="${t('Закрыть','Close')}">✕</button></div><div id="related"><p>${t('Ищем связанные файлы…','Looking for related files…')}</p></div>`
  modal.querySelector('button').onclick=()=>modal.close()
  modal.showModal()
  loadIcons(modal)
  const related=$('related')
  try{
    const plan=await api.UninstallPlan(app.Path)
    if(related.isConnected&&modal.open)showPlan(related,plan,true)
  }catch(e){related.textContent=local(e)}
}

let scanning=false
function disk(){
  view.innerHTML=`<div class="stack"><div class="card">
    <h2>${t('Что занимает место','Storage breakdown')}</h2>
    <p>${t('Проверим доступные папки на системном диске. Внешние диски и повторные точки монтирования пропускаются.','Scans accessible folders on the startup disk. External volumes and duplicate mount points are skipped.')}</p>
    <div class="actions"><button id="choose">${icon('folder')} ${t('Выбрать папку','Choose folder')}</button>
      <button class="primary" id="whole">${icon('drive')} ${t('Анализировать весь диск','Analyze entire disk')}</button></div>
    </div><div id="inventory"></div></div>`
  async function analyze(whole){
    const token=generation
    const list=$('inventory')
    scanning=true
    $('choose').disabled=$('whole').disabled=true
    list.innerHTML=`<div class="empty"><div class="busy"></div><p id="count">${t('Анализируем…','Analyzing…')}</p>
      <button id="cancelScan">${t('Отмена','Cancel')}</button></div>`
    $('cancelScan').onclick=()=>api.CancelDisk()
    const timer=setInterval(async()=>{
      const count=await api.DiskProgress()
      if(token===generation&&$('count'))$('count').textContent=t('Файлов проверено · ','Files scanned · ')+number(count)
    },500)
    try{
      const data=await api.Analyze(whole)
      if(token!==generation)return
      if(!data.Path){list.innerHTML='';return}
      const entries=data.Entries||[]
      list.innerHTML=`<div class="card"><h2>${size(data.Total)}</h2><p class="path">${escapeHTML(data.Path)} · ${t('Пропущено','Skipped')} ${data.Skipped}</p>
        ${entries.slice(0,100).map((row,i)=>`<div class="row">${icon(row.Dir?'folder':'file')}<div class="grow">${escapeHTML(row.Name)}
          <div class="bar" style="margin-top:7px"><i style="width:${100*row.Size/(entries[0].Size||1)}%"></i></div></div>
          <b>${size(row.Size)}</b><button class="mini" data-reveal="${i}">Finder</button></div>`).join('')}
        ${entries.length>100?`<p>${t('Показаны 100 крупнейших объектов','Showing the 100 largest items')}</p>`:''}</div>`
      bindReveal(entries)
    }catch(e){list.textContent=local(e)}
    finally{
      clearInterval(timer)
      scanning=false
      if(token===generation)$('choose').disabled=$('whole').disabled=false
    }
  }
  $('choose').onclick=()=>analyze(false)
  $('whole').onclick=()=>analyze(true)
}
async function diag(){
  const token=generation
  busy(t('Измеряем нагрузку процессов…','Measuring CPU usage…'))
  const result=await api.Diagnose()
  if(token!==generation)return
  const agents=(result.Agents||[]).map(Path=>({Path}))
  const issues=[]
  if(metrics.Disk&&metrics.Free/metrics.Disk<.1)issues.push(t('Свободно менее 10% диска. Проверьте крупные файлы в разделе «Анализ диска».','Under 10% free. Check large folders in Disk usage.'))
  if(metrics.Pressure&&metrics.Pressure!=='В норме')issues.push(t('Повышенное давление памяти. Сохраните работу и закройте ненужные приложения.','Elevated memory pressure. Save your work and close unused apps.'))
  if(metrics.Thermal&&metrics.Thermal!=='В норме')issues.push(t('Тепловая нагрузка выше нормы. Приостановите ресурсоёмкие задачи.','Elevated thermal load. Pause demanding tasks.'))
  if(result.High?.length)issues.push(t('Эти процессы использовали от 50% ядра в трёх замерах подряд.','These processes used at least 50% of a core for three consecutive samples.'))
  view.innerHTML=`<div class="stack">
    <div class="card"><h2>${t('Диагностика','Diagnostics')}</h2>
      ${issues.map(issue=>`<p>${issue}</p>`).join('')||`<p>${t('Высокой нагрузки не обнаружено.','No high load detected.')}</p>`}
      ${(result.High||[]).map(row=>`<div class="row"><span class="grow">${escapeHTML(row.Name)}</span><b>${number(row.Load)}%</b></div>`).join('')}
      ${notes(result.Notes)}<div class="actions"><button id="again">${t('Проверить снова','Check again')}</button></div></div>
    <div class="card"><h2>${t('Автозапуск','Startup')}</h2>
      <p>${t('Проверить и изменить список активных служб можно в системных настройках.','Review and manage enabled services in System Settings.')}</p>
      <button class="primary" id="login">${t('Объекты входа','Login items')} ${icon('arrow')}</button>
      <details><summary>${t('Фоновые службы','Background services')} · ${agents.length}</summary>
      ${agents.map((row,i)=>`<div class="row"><span class="grow path">${escapeHTML(row.Path)}</span>
        <button class="mini" data-reveal="${i}">Finder</button></div>`).join('')}</details></div></div>`
  $('login').onclick=()=>api.LoginSettings()
  $('again').onclick=()=>navigate('diag')
  bindReveal(agents)
}
function preference(name,label,options,help=''){
  const control=options?`<select data-pref="${name}">${Object.entries(options).map(([v,text])=>`<option value="${v}" ${prefs[name]===v?'selected':''}>${text}</option>`).join('')}</select>`:
    `<input type="checkbox" role="switch" data-pref="${name}" ${prefs[name]?'checked':''}>`
  return `<label class="row"><div class="grow">${label}${help?`<small>${help}</small>`:''}</div>${control}</label>`
}
async function settings(){
  const token=generation
  let paths=[],failure=''
  try{paths=await api.Exclusions()||[]}catch(e){failure=String(e)}
  if(token!==generation)return
  const system=t('Системная','System')
  view.innerHTML=`<div class="stack">
    <div class="card"><h2>${t('Оформление и язык','Appearance and language')}</h2>
      ${preference('Theme',t('Тема','Theme'),{system,light:t('Светлая','Light'),dark:t('Тёмная','Dark'),darcula:'Darcula',ocean:'Blue Ocean'})}
      ${preference('Glass','Liquid Glass',null,t('Полупрозрачные панели и размытие фона','Translucent panels and background blur'))}
      ${preference('Language',t('Язык','Language'),{system:t('Системный','System'),ru:'Русский',en:'English'})}
    </div>
    <div class="card"><h2>${t('Строка меню','Menu bar')}</h2>
      ${preference('Pinned',t('Показывать в строке меню','Show in menu bar'),null,t('Закрытие окна сохраняет мониторинг. Для выхода нажмите ⌘Q.','Monitoring continues when the window closes. Press ⌘Q to quit.'))}
      ${preference('Metric',t('Индикатор','Indicator'),{...metricNames(),icon:t('Только иконка','App icon only')},t('Нажмите на индикатор, чтобы открыть график и сводку.','Click the indicator for a chart and summary.'))}
    </div>
    <div class="card"><h2>${t('Исключения','Exclusions')}</h2><p>${t('Защищённые папки пропускаются при очистке и удалении приложений.','Protected folders are skipped during cleanup and app removal.')}</p>
    ${failure?escapeHTML(failure):`<button id="addFolder">${icon('folder')} ${t('Добавить папку','Add folder')}</button>`}
    ${paths.map((path,i)=>`<div class="row"><span class="grow path">${escapeHTML(path)}</span>
      <button class="mini" data-remove="${i}">${t('Убрать из списка','Remove exclusion')}</button></div>`).join('')}</div>
    <small>MacCleaner 0.2.0 · Apple Silicon · MIT</small></div>`
  view.querySelectorAll('[data-pref]').forEach(control=>control.onchange=async()=>{
    const value=control.type==='checkbox'?control.checked:control.value
    prefs=await api.Configure({...prefs,[control.dataset.pref]:value})
    updateLabels()
    if(page==='settings')settings()
  })
  async function edit(path){
    await api.EditExclusion(path)
    if(token===generation)settings()
  }
  if($('addFolder'))$('addFolder').onclick=()=>edit('')
  view.querySelectorAll('[data-remove]').forEach(button=>button.onclick=()=>edit(paths[button.dataset.remove]))
}
let refreshing=false
async function update(){
  if(refreshing)return
  refreshing=true
  try{
    metrics=await api.Metrics()
    if(metrics.Indicator!==prefs.Metric){
      prefs.Metric=metrics.Indicator
      const selector=document.querySelector('[data-pref=Metric]')
      if(selector)selector.value=metrics.Indicator
    }
    if(!samples.length||metrics.Time-samples.at(-1).Time>4000)samples=await api.History()||[]
    else if(metrics.Time!==samples.at(-1).Time){
      samples.push({Time:metrics.Time,CPU:metrics.CPU,RAM:metrics.Used/metrics.RAM*100,Heat:metrics.Temperature,Power:metrics.Battery,Disk:metrics.Free/1e9})
      if(samples.length>1800)samples.shift()
    }
    $('device').innerHTML=icon('mac')+`<div>${escapeHTML(metrics.Chip||metrics.Model||'Mac')}<small>${escapeHTML(metrics.System)}</small></div>`
    if(page==='home'){
      processRows=await api.Tasks()||[]
      const active=new Set()
      for(const row of processRows){
        const id=taskID(row)
        active.add(id)
        const log=processLog.get(id)||new TaskHistory()
        log.push(row,Date.now())
        processLog.set(id,log)
      }
      for(const key of processLog.keys())if(!active.has(key)&&key!==focusTask)processLog.delete(key)
      if(page==='home'){renderTasks();draw()}
    }
  }finally{refreshing=false}
}
async function start(){
  prefs=await api.Configure(await api.Preferences())
  await update()
  navigate('home')
  await update()
  setInterval(()=>{if(!document.hidden)update()},2000)
  document.addEventListener('visibilitychange',()=>{if(!document.hidden)update()})
  window.addEventListener('resize',draw)
}
start().catch(e=>{view.textContent=String(e)})
})()
