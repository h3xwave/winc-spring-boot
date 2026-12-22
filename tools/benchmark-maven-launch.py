#!/usr/bin/env python3
"""Disposable synthetic Spring Boot reactor benchmark; keeps artifacts privately in tmp."""
import argparse, csv, hashlib, json, os, pathlib, random, re, statistics, subprocess, tempfile, time
P=pathlib.Path
ap=argparse.ArgumentParser()
ap.add_argument('baseline',type=P); ap.add_argument('candidate',type=P)
ap.add_argument('--maven-home',required=True,type=P); ap.add_argument('--java-home',required=True,type=P)
ap.add_argument('--seed',type=P,help='already prepared Maven local repo containing public dependencies only')
ap.add_argument('--pairs',type=int,default=12); ap.add_argument('--warmups',type=int,default=2)
ap.add_argument('--seed-only',action='store_true',help='download/seed public dependencies online only on explicit request')
ap.add_argument('--trace',action='store_true',help='separate post-benchmark execve trace, never timed')
a=ap.parse_args(); root=P(tempfile.mkdtemp(prefix='winc-launch-data-')); local=root/'m2'
print(root,flush=True)
if a.seed: subprocess.run(['cp','-a',str(a.seed.resolve()),str(local)],check=True)
local.mkdir(exist_ok=True)
workspace=root/'reactor'; workspace.mkdir()
def put(path,text):
 p=workspace/path;p.parent.mkdir(parents=True,exist_ok=True);p.write_text(text)
coords='<groupId>example.wincbench</groupId><artifactId>reactor</artifactId><version>1</version>'
project='<project><modelVersion>4.0.0</modelVersion>'
put('pom.xml',project+coords+'''<packaging>pom</packaging><modules><module>peer</module><module>boot app</module></modules>
<properties><maven.compiler.source>17</maven.compiler.source><maven.compiler.target>17</maven.compiler.target></properties><build><pluginManagement><plugins><plugin><groupId>org.apache.maven.plugins</groupId><artifactId>maven-compiler-plugin</artifactId><version>3.13.0</version></plugin></plugins></pluginManagement></build></project>''')
child=project+'<parent>'+coords+'</parent>'
put('peer/pom.xml',child+'<artifactId>peer</artifactId></project>')
put('boot app/pom.xml',child+'''<artifactId>app</artifactId><dependencies>
<dependency><groupId>org.springframework.boot</groupId><artifactId>spring-boot-starter</artifactId><version>3.5.16</version></dependency>
<dependency><groupId>example.wincbench</groupId><artifactId>peer</artifactId><version>1</version></dependency>
</dependencies><profiles><profile><id>bench</id><dependencies>
<dependency><groupId>org.apache.commons</groupId><artifactId>commons-lang3</artifactId><version>3.12.0</version></dependency>
</dependencies></profile></profiles></project>''')
put('.winc/spring-boot-go.json',json.dumps(dict(version=1,apps=[dict(id='boot',module='boot app',mainClass='example.bench.App',mavenProfiles=['bench'],profiles=['bench'])])))
put('boot app/src/main/java/example/bench/App.java','''package example.bench;
import org.springframework.boot.*;
import org.springframework.boot.autoconfigure.SpringBootApplication;
import org.springframework.boot.context.event.ApplicationReadyEvent;
import org.springframework.context.ApplicationListener;
@SpringBootApplication
public class App {
  public static void main(String[] args) {
    var app = new SpringApplication(App.class);
    app.setWebApplicationType(WebApplicationType.NONE);
    app.addListeners((ApplicationListener<ApplicationReadyEvent>) e -> {
      try { Class.forName("org.apache.commons.lang3.StringUtils"); }
      catch(ClassNotFoundException x) { throw new IllegalStateException(x); }
      System.out.println("BENCH_READY peer=" + Peer.value());
    });
    try (var ignored = app.run(args)) {}
  }
}
''')
env={k:v for k,v in os.environ.items() if k not in ('JAVA_TOOL_OPTIONS','JDK_JAVA_OPTIONS','_JAVA_OPTIONS','MAVEN_ARGS','MAVEN_OPTS','WINC_MAVEN_TIMINGS','M2_HOME')}
home=root/'home';home.mkdir()
env.update(HOME=str(home),USERPROFILE=str(home),MAVEN_HOME=str(a.maven_home.resolve()),JAVA_HOME=str(a.java_home.resolve()),XDG_CACHE_HOME=str(root/'cache'),LOCALAPPDATA=str(root/'cache'),WINC_MAVEN_TIMINGS='1')
env['PATH']=str(a.java_home.resolve()/'bin')+os.pathsep+str(a.maven_home.resolve()/'bin')+os.pathsep+env.get('PATH','')
def build_peer(value): put('peer/src/main/java/example/bench/Peer.java','package example.bench; public class Peer {public static int value(){return %d;}}'%value)
def invoke(binary, value, label, trace=False):
 argv=['timeout','--kill-after=5s','120s',str(binary.resolve()),'run','--root',str(workspace),'--app','boot']
 if trace: argv=['strace','-qq','-f','-e','trace=execve','-s','8192','-o',str(root/(label+'.execve'))]+argv
 build_peer(value)
 log=root/(label+'.log')
 begin=time.monotonic_ns(); started=ready=None; stages=''
 with log.open('w') as out, subprocess.Popen(argv,cwd=workspace,env=env,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,text=True,bufsize=1) as run:
  for line in run.stdout:
   now=time.monotonic_ns()
   out.write(line)
   if re.search(r'\bStarted App in\b',line): started=now
   if line.strip()==f'BENCH_READY peer={value}': ready=now
   if 'compile+classpath=' in line or (re.search(r'Maven .*=',line) and '[Spring Boot]' in line): stages=line.strip()
  code=run.wait(); end=time.monotonic_ns()
 if code or not started or not ready:
  raise RuntimeError(f'{label}: exit {code}, no expected Spring Started + ApplicationReadyEvent/peer={value}; see {log}')
 return [(started-begin)/1e6,(ready-begin)/1e6,(end-begin)/1e6,stages]
put('.mvn/maven.config',('-o\n' if not a.seed_only else '')+'-Dmaven.repo.local='+str(local)+'\n')
if a.seed_only:
 invoke(a.baseline,100,'seed'); print('public repo:',local,flush=True);raise SystemExit
binaries={'A':a.baseline,'B':a.candidate}
for key,b in binaries.items(): print(key,hashlib.sha256(b.read_bytes()).hexdigest(),flush=True)
for i in range(a.warmups):
 for j,ver in enumerate('AB'): invoke(binaries[ver],100+i*2+j,f'warm-{i}-{ver}')
orders=['AB','BA']*(a.pairs//2)+(['AB'] if a.pairs%2 else [])
random.Random(63019).shuffle(orders)
with (root/'runs.csv').open('w',newline='') as f:
 w=csv.writer(f);w.writerow(['pair','order','variant','peer','started_ms','ready_ms','exit_ms','maven_stages'])
 pairs=[]
 for i,order in enumerate(orders):
  row={}
  for j,ver in enumerate(order):
   value=1000+i*2+j
   result=invoke(binaries[ver],value,f'{i:02}-{ver}')
   w.writerow([i,order,ver,value]+result);f.flush();row[ver]=result[1]
  pairs.append(row)
 if pairs:
  print('ready median ms A B paired-ms(B-A) paired % improvement:',round(statistics.median(x['A'] for x in pairs),1),round(statistics.median(x['B'] for x in pairs),1),round(statistics.median(x['B']-x['A'] for x in pairs),1),round(statistics.median((x['A']-x['B'])/x['A']*100 for x in pairs),1))
if a.trace:
 for i,ver in enumerate('AB'):
  invoke(binaries[ver],9000+i,f'trace-{ver}',True)
  lines=(root/f'trace-{ver}.execve').read_text().splitlines()
  launches=[l for l in lines if '= 0' in l and ('org.codehaus.plexus.classworlds.launcher.Launcher' in l or 'org.apache.maven.wrapper.MavenWrapperMain' in l)]
  print(ver,'Maven JVM execs:',len(launches),flush=True)
