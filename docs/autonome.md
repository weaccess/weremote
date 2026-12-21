# Tester la liaison sans Tailscale

Ce test utilise deux conteneurs Linux sur la même machine. L’agent envoie une mire animée. Il ne lit aucun écran et n’exécute aucune commande de contrôle. Aucun compte Tailscale, Headscale, DNS public, certificat OVH ou port entrant sur le poste n’est nécessaire.

```text
Chromium ── HTTP local + TURN/TCP ──► serveur WeRemote
                                      ▲
                                      │ WSS, TLS 1.3 mutuel, TCP 8443 interne
                                      │ connexion initiée par l’agent
                                      │
                               agent ─┴─ UDP local ── TailRTC
```

Le projet Compose `weremote-autonomous` est indépendant de l’ancien pilote. Les ports de la console et du relais restent sur la boucle locale. L’agent utilise uniquement le réseau interne Docker et ne publie aucun port. Le serveur et l’agent peuvent communiquer sur ce réseau privé. Cette configuration ne simule pas un pare-feu d’entreprise. Voir [l’audit et les limites](audit-tailremote.md).

## Démarrer

Sur Linux avec Git, Docker Compose v2 et OpenSSL 3, depuis le dépôt existant, lancer les commandes suivantes. Utiliser un compte ayant accès à Docker.

```sh
cd /srv/weremote
git pull --ff-only
./autonomous.sh
```

La première compilation nécessite un accès aux dépôts des dépendances. Le script génère les identités locales dans `.autonomous/`, compile l’image et affiche un lien privé. Utiliser les ports par défaut 18787 et 13478 ou définir `WEREMOTE_HTTP_PORT` et `WEREMOTE_TURN_PORT` avant de lancer le script. Un fichier `.env` peut aussi définir ces variables.

**Si Chromium tourne sur le VPS**, ouvrir directement le lien indiqué. **Si Chromium tourne sur le poste administrateur**, créer deux redirections SSH locales. Par exemple, avec le port SSH 32133, remplacer `adresse-du-vps` par l’adresse du serveur. Laisser cette fenêtre ouverte.

```powershell
ssh -N -p 32133 -L 18787:127.0.0.1:18787 -L 13478:127.0.0.1:13478 codex@adresse-du-vps
```

Conserver les mêmes ports des deux côtés. SSH sert uniquement à rejoindre la console et son relais privés pour le test. Ouvrir le lien complet sur le poste administrateur dans Chrome ou Edge. Ne pas remplacer `127.0.0.1` par le nom du VPS. Ne pas partager le lien, qui donne accès au laboratoire pendant la vie du serveur.

## Résultat attendu

1. Vérifier la mention **Agent autonome**, puis cliquer sur **Lancer le test**.
2. Attendre **Connecté**. Vérifier la mire, le codec décodé, DTLS, les deux canaux ouverts et le retour du ping. H.265 est prioritaire si disponible. H.264 est un résultat valide.
3. Cliquer sur **Arrêter le test**, puis relancer. Chaque réservation dure au maximum 60 secondes. Après un rechargement de page, réutiliser le lien complet.

Pour retrouver le lien, diagnostiquer ou arrêter le projet, utiliser la fonction suivante dans un terminal du serveur.

```sh
autonome() { docker compose -p weremote-autonomous -f compose.autonomous.yaml "$@"; }
autonome ps
autonome logs --tail 20 agent
autonome exec -T weremote cat /run/weremote/url
# Une fois les tests terminés
autonome down
```

Si le navigateur affiche **Agent indisponible**, vérifier les journaux de l’agent, l’horloge et la validité des certificats. Si la page s’ouvre mais la vidéo ne démarre pas, vérifier aussi la redirection du port TURN. Garder les ports privés. Le serveur ne bascule pas sur une mire locale si l’agent est absent.

Les identités de laboratoire sont valables 30 jours. Garder le dossier parent `.autonomous/` privé (mode 0700). Chaque conteneur n’a accès qu’à son propre sous-dossier en lecture seule. Pour renouveler les deux identités après arrêt, exécuter `mv .autonomous ".autonomous-$(date +%s)"` puis `./autonomous.sh`. Protéger aussi l’archive, qui contient les anciennes clés. Ne pas réutiliser ces clés sur des postes réels.

## Vérification automatisée

Sur la machine Linux qui héberge le laboratoire démarré, avec Chromium et les dépendances Python de [tests/requirements.txt](../tests/requirements.txt), exécuter les contrôles suivants depuis la racine du dépôt.

```sh
python3 tests/autonomous.py
```

Le test vérifie l’isolation déclarée de l’agent, négocie deux sessions puis interrompt volontairement l’agent pendant une troisième. Il vérifie la détection de coupure, le refus d’une nouvelle session sans agent et la reconnexion après redémarrage. Avec `CHECK_EXPIRY=1 python3 tests/autonomous.py`, il vérifie aussi que le serveur libère la réservation après 60 secondes lorsque le JavaScript du premier onglet est suspendu. Éviter les essais manuels en parallèle.

**Résultats obtenus dans Codex** — Chromium a décodé la mire H.264 avec DTLS et les deux canaux. Un essai complémentaire avec un client Pion et FFmpeg a validé 20 images H.265 Main en 640 × 360 et le pong. Ce contrôle HEVC séparé ne fait pas partie du script Chromium. Aucun test sur un bureau Windows réel ni entre deux réseaux Internet n’est inclus.
