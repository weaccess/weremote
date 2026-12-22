"""Inspect Compose or the running controller without printing credentials."""
import json
import os
from pathlib import Path
import re
import sys
import tempfile

PORTAL = 'DIRECTORY_GUESTS'
TECH = 'DIRECTORY_GUEST_TECHNICIANS'
RELAY = 'DIRECTORY_RELAY_HOST'
MODES = {'enable': ('true', 'true'), 'downloads': ('true', 'false'), 'disable': ('false', 'false')}


def describe(env):
    if not env.get(RELAY):
        return 'port HTTPS partagé inactif, voir docs/port-partage.md'
    if PORTAL not in env or TECH not in env:
        return 'ancienne configuration du contrôleur, vérifier la version déployée'
    if env[PORTAL] != 'true':
        return 'portail désactivé (404 sur les deux pages)'
    if env[TECH] != 'true':
        return 'téléchargements seuls, création de codes désactivée'
    return 'téléchargements et techniciens sans compte activés'


def configure(env, mode):
    if mode != 'disable' and not env.get(RELAY):
        sys.exit('Configurer le port HTTPS partagé au préalable, voir docs/port-partage.md.')
    if PORTAL in os.environ or TECH in os.environ:
        sys.exit(f'Variables du shell prioritaires. Exécuter unset {PORTAL} {TECH} puis réessayer.')
    path = Path('.env.directory')
    if path.is_symlink():
        sys.exit('Lien symbolique détecté. Modifier les deux options dans le fichier cible.')
    original = path.read_bytes()
    content = original
    for name in (PORTAL, TECH):
        pattern = rb'(?m)^[ \t]*(?:export[ \t]+)?' + name.encode() + rb'[ \t]*=[^\n]*(?:\n|$)'
        content = re.sub(pattern, b'', content)
    if content and not content.endswith(b'\n'):
        content += b'\n'
    portal, tech = MODES[mode]
    content += f'{PORTAL}={portal}\n{TECH}={tech}\n'.encode()
    if content != original:
        tmp = tempfile.NamedTemporaryFile(dir=path.parent, prefix='.env.directory.', delete=False)
        try:
            with tmp:
                tmp.write(content)
            os.replace(tmp.name, path)
        finally:
            Path(tmp.name).unlink(missing_ok=True)
    print(f'{PORTAL}={portal}  {TECH}={tech}')
    print('Appliquer la configuration avec ./directory.sh start')


if __name__ == '__main__':
    action = sys.argv[1]
    try:
        config = json.load(sys.stdin)
    except json.JSONDecodeError:
        sys.exit('Configuration Docker illisible.')
    if action == 'live':
        live = dict(item.split('=', 1) for item in config if '=' in item)
        print('Contrôleur en cours —', describe(live))
    else:
        env = config['services']['weremote']['environment']
        if action == 'status':
            print('Prochain démarrage —', describe(env))
        else:
            configure(env, action)
