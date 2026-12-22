"""Time to first input and idle memory of terminal coding agents, on macOS.

Each agent runs in an empty home, with a fake key and a model address that does
not exist, so no model is called. It ends only processes it started, but an
agent can still touch the system by itself: try a new one with care.

    pip install pyte
    python3 2026-12-22-terminal-agents.py dcode=bin/dcode claude=$(which claude) \
        codex=$(which codex) opencode=$(which opencode)
"""
import os,pty,time,select,sys,subprocess,tempfile,shutil,signal,fcntl,termios,struct,json,re,statistics as st
from concurrent.futures import ThreadPoolExecutor
import pyte
FAKE='benchmark-not-a-real-key-000000000000'; DEAD='http://127.0.0.1:9'
BIN={}  # name: path of the executable, from the command line
MARK='qzj'
def setup(name,home,proj):
    env={'HOME':home,'PATH':'/usr/bin:/bin:/usr/sbin:/sbin','TERM':'xterm-256color','COLORTERM':'truecolor','LANG':'en_US.UTF-8','SHELL':'/bin/zsh','USER':os.environ['USER'],'TMPDIR':home+'/tmp','XDG_CONFIG_HOME':home+'/.config','XDG_DATA_HOME':home+'/.data','XDG_STATE_HOME':home+'/.state','XDG_CACHE_HOME':home+'/.cache','XDG_RUNTIME_DIR':home+'/run'}
    for d in ('tmp','run','.config','.data','.state','.cache'): os.makedirs(home+'/'+d,exist_ok=True)
    w=lambda p,t:(os.makedirs(os.path.dirname(p),exist_ok=True),open(p,'w').write(t))
    a=[BIN[name]]
    if name=='dcode': env.update(DCODE_API_KEY=FAKE,DCODE_BASE_URL=DEAD,DCODE_SOCKET=home+'/run/d.sock')
    if name=='claude':
        env.update(ANTHROPIC_API_KEY=FAKE,ANTHROPIC_BASE_URL=DEAD,DISABLE_AUTOUPDATER='1',CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC='1')
        w(home+'/.claude.json',json.dumps({'hasCompletedOnboarding':True,'theme':'dark','customApiKeyResponses':{'approved':[FAKE[-20:]],'rejected':[]},'projects':{proj:{'hasTrustDialogAccepted':True,'hasCompletedProjectOnboarding':True}}}))
    if name=='codex':
        env.update(CODEX_HOME=home+'/.codex',BENCH_KEY=FAKE)
        w(home+'/.codex/config.toml','model="bench"\nmodel_provider="bench"\ncheck_for_update_on_startup=false\n[analytics]\nenabled=false\n[model_providers.bench]\nname="bench"\nbase_url="%s/v1"\nenv_key="BENCH_KEY"\nwire_api="responses"\n[projects."%s"]\ntrust_level="trusted"\n'%(DEAD,proj))
    if name=='opencode':
        env.update(OPENCODE_DISABLE_AUTOUPDATE='1',ANTHROPIC_API_KEY=FAKE)
        w(home+'/.config/opencode/opencode.json',json.dumps({'autoupdate':False,'share':'disabled','provider':{'anthropic':{'options':{'baseURL':DEAD}}}}))
    return a,env
ANS=[(rb'\x1b\[6n',b'\x1b[1;1R'),(rb'\x1b\[0?c',b'\x1b[?62;22c'),(rb'\x1b\[\?u',b'\x1b[?0u'),(rb'\x1b\]10;\?',b'\x1b]10;rgb:ffff/ffff/ffff\x1b\\'),(rb'\x1b\]11;\?',b'\x1b]11;rgb:0000/0000/0000\x1b\\'),(rb'\x1b\[>0?q',b'\x1bP>|bench\x1b\\'),(rb'\x1b\[\?(\d+)\$p',None)]
def table():
    out=subprocess.run(['ps','-axo','pid=,ppid=,comm='],capture_output=True,text=True).stdout
    return {int(l.split(None,2)[0]):(int(l.split(None,2)[1]),l.split(None,2)[2]) for l in out.splitlines() if len(l.split(None,2))==3}
def ours(p,home):
    return ('HOME='+home+' ') in subprocess.run(['ps','eww','-o','command=','-p',str(p)],capture_output=True,text=True).stdout
def tree(pid,before,home):
    t=table(); got={pid} if pid in t else set(); grew=True
    while grew:
        new={p for p,(pp,_) in t.items() if pp in got}-got; grew=bool(new); got|=new
    return [p for p in got|{p for p in t if p not in before and ours(p,home)} if p in t]
def footprint(pids):
    tot=0
    for p in pids:
        o=subprocess.run(['footprint','-p',str(p),'-f','bytes'],capture_output=True,text=True).stdout
        m=re.search(r'Footprint: ([\d.]+) B',o); tot+=float(m[1]) if m else 0
    return tot/1048576
def rss(pids):
    o=subprocess.run(['ps','-o','rss=','-p',','.join(map(str,pids))],capture_output=True,text=True).stdout
    return sum(map(int,o.split()))/1024
def new(name):
    home=os.path.realpath(tempfile.mkdtemp(prefix='b',dir='/tmp')); proj=home+'/p'; os.mkdir(proj); subprocess.run(['git','init','-q',proj])
    return home,proj,*setup(name,home,proj)
def run(ctx,settle=0,limit=15):
    home,proj,a,env=ctx; m,s=pty.openpty(); fcntl.ioctl(s,termios.TIOCSWINSZ,struct.pack('HHHH',35,110,0,0))
    at=termios.tcgetattr(s); at[3]&=~termios.ECHO; termios.tcsetattr(s,termios.TCSANOW,at)
    scr=pyte.Screen(110,35); stm=pyte.ByteStream(scr); before=table()
    t=time.perf_counter(); p=subprocess.Popen(a,stdin=s,stdout=s,stderr=s,env=env,cwd=proj,start_new_session=True); os.close(s)
    seen=None; sent=0; res={}
    try:
        while time.perf_counter()-t<limit:
            now=time.perf_counter()-t
            if seen is None and now-sent>.01: os.write(m,MARK.encode()); sent=now
            if select.select([m],[],[],.005)[0]:
                try: d=os.read(m,1<<16)
                except OSError: break
                for q,r in ANS:
                    for x in re.finditer(q,d): os.write(m,r if r else b'\x1b[?'+x[1]+b';2$y')
                try: stm.feed(re.sub(rb'\x1b\[[>=<?][\d;:]*[a-zA-Z]',b'',d) if b'\x1b[>' in d or b'\x1b[<' in d or b'\x1b[=' in d else d)
                except Exception: pass
                if seen is None and any(MARK in l for l in scr.display): seen=time.perf_counter()-t
            if seen is not None and time.perf_counter()-t>=seen+settle: break
        if settle:
            pids=tree(p.pid,before,home); res=dict(footprint=footprint(pids),rss=rss(pids),procs=len(pids))
    finally:
        mine=tree(p.pid,before,home)
        for q in mine:
            try: os.kill(q,signal.SIGTERM)
            except OSError: pass
        try: p.wait(.4)
        except Exception: pass
        for q in mine:
            try: os.kill(q,signal.SIGKILL)
            except OSError: pass
        try: p.wait(2)
        except Exception: pass
        os.close(m)
    return dict(ms=seen and seen*1000,screen='\n'.join(l.rstrip() for l in scr.display if l.strip()),**res)
if __name__=='__main__':
    BIN.update((n,os.path.realpath(p)) for n,p in (x.split('=',1) for x in sys.argv[1:]))
    ctx={n:new(n) for n in BIN}; ms={n:[] for n in BIN}; mem={n:[] for n in BIN}
    try:
        with ThreadPoolExecutor(4) as x: list(x.map(lambda n:run(ctx[n],3),BIN))
        for i in range(15):
            for n in list(BIN)[i%len(BIN):]+list(BIN)[:i%len(BIN)]: ms[n].append(run(ctx[n])['ms'])
        with ThreadPoolExecutor(4) as x:
            for _ in range(5):
                for n,r in zip(BIN,x.map(lambda n:run(ctx[n],5),BIN)): mem[n].append(r)
    finally:
        for c in ctx.values(): shutil.rmtree(c[0],ignore_errors=True)
    f=lambda v:'%.1f [%.1f-%.1f]'%(st.median(v),min(v),max(v))
    for n in BIN:
        ok=[v for v in ms[n] if v]
        print(n,'| ms n=%d'%len(ok),f(ok),'| footprint MB',f([r['footprint'] for r in mem[n]]),'| rss MB',f([r['rss'] for r in mem[n]]),'| procs',{r['procs'] for r in mem[n]},'| exe MB %.1f'%(os.path.getsize(BIN[n])/1048576))
    json.dump({'first_input_ms':ms,'idle_memory_mb':{n:[{k:v for k,v in r.items() if k!='screen'} for r in v] for n,v in mem.items()}},open('result.json','w'),indent=1)
    for n in BIN: print('==',n); print(mem[n][-1]['screen'][:500])
