"""Exercise the actual permission prompt and scanner activity on a fresh CI emulator."""
import re
import subprocess
import time
import xml.etree.ElementTree as ET


def shell(*args):
    return subprocess.check_output(['adb', 'shell', *map(str, args)], text=True, timeout=25)


def locate(predicate, scroll=False):
    for attempt in range(5):
        dump=shell('uiautomator', 'dump', '/sdcard/camera-test.xml')
        if 'dumped to' not in dump:
            time.sleep(1)
            continue
        tree=ET.fromstring(shell('cat', '/sdcard/camera-test.xml'))
        for node in tree.iter('node'):
            if predicate(node.attrib):
                return node.attrib
        if scroll and attempt==0:
            view=next((v for v in tree.iter('node') if v.get('class')=='android.widget.ScrollView'),None)
            if view is not None:
                x,y,r,b=map(int,re.findall(r'\d+',view.get('bounds')))
                shell('input','swipe',(x+r)//2,b-80,(x+r)//2,y+80,400)
        time.sleep(0.5)
    tree=ET.fromstring(shell('cat','/sdcard/camera-test.xml'))
    raise AssertionError([(node.get('text'),node.get('resource-id'),node.get('bounds')) for node in tree.iter('node')])


def tap(node):
    x,y,r,b=map(int,re.findall(r'\d+',node['bounds']))
    shell('input','tap',(x+r)//2,(y+b)//2)


def scan():
    tap(locate(lambda n:n['text']=='Scanner un QR code'))


def permission(*choices):
    tap(locate(lambda n:n['resource-id'].split('/')[-1] in choices))


def check_default_screen(path):
    nodes=[n.attrib for n in ET.fromstring(shell('cat',path)).iter('node')]
    assert not any(n['class']=='android.widget.EditText' or n['text']=='Vérifier le code' for n in nodes)
    def bounds(label):
        node=next(n for n in nodes if n['text']==label and n['enabled']=='true')
        return list(map(int,re.findall(r'\d+',node['bounds'])))
    qr=bounds('Scanner un QR code')
    manual=bounds('Saisie manuelle')
    assert qr[3]<=manual[1] and qr[3]-qr[1]>manual[3]-manual[1]


# No keyboard or permission request on launch. Try the fallback without a camera first.
check_default_screen('/sdcard/screen.xml')
tap(locate(lambda n:n['text']=='Saisie manuelle'))
locate(lambda n:n['class']=='android.widget.EditText' and n['enabled']=='true' and n['text']=='directory.remote.weaccess.pro')
locate(lambda n:n['text']=='Vérifier le code',scroll=True)
tap(locate(lambda n:n['text']=='Masquer la saisie manuelle'))
locate(lambda n:n['text']=='Saisie manuelle')
check_default_screen('/sdcard/camera-test.xml')
print('PASS: QR first, manual fields hidden, manual entry opened and closed')

# Only the public help pages contain no personal data. Never take screenshots of consent,
# invitation codes or a support session.
if shell("getprop","ro.build.version.sdk").strip()=="35":
    from pathlib import Path
    folder=Path("play-screens")
    folder.mkdir(exist_ok=True)
    tap(locate(lambda n:n['text']=='Fonctionnement et confidentialité',scroll=True))
    for label,filename in (("Demander de l’aide","assistance"),("Vos choix de partage","confidentialite")):
        locate(lambda n:n["text"]==label)
        subprocess.run(["adb","exec-out","screencap","-p"],stdout=(folder/(filename+".png")).open("wb"),check=True)
        if filename=="assistance": tap(locate(lambda n:n["text"]=="Mes données et mes choix",scroll=True))
    shell("input","keyevent","KEYCODE_BACK")
    locate(lambda n:n["text"]=="Demander de l’aide")
    shell("input","keyevent","KEYCODE_BACK")
scan()
permission('permission_deny_button')
locate(lambda n:'Caméra refusée' in n['text'])
locate(lambda n:n['text']=='Masquer la saisie manuelle')
locate(lambda n:n['class']=='android.widget.EditText' and n['enabled']=='true')
scan()
permission('permission_allow_button','permission_allow_foreground_only_button')
locate(lambda n:'Scannez le QR code d’inscription' in n['text'])
time.sleep(2)
assert 'pro.weaccess.assist.ScanActivity' in shell('dumpsys','activity','top')
shell('input','keyevent','KEYCODE_BACK')
locate(lambda n:'Scan interrompu' in n['text'])
# The permission persists. A second scan opens the camera directly.
scan()
locate(lambda n:'Scannez le QR code d’inscription' in n['text'])
shell('input','keyevent','KEYCODE_BACK')
locate(lambda n:'Scan interrompu' in n['text'])
print('PASS: camera denied, manual fallback, camera granted, scanner opened twice and cancelled')
