# Étape 3 — Tester la liaison sur plusieurs réseaux

Le [pilote Windows](wan.md) doit déjà fonctionner. Cette étape utilise uniquement la mire. Elle vérifie que le poste peut joindre le serveur par une connexion TCP sortante, détecter une coupure silencieuse et se rendre à nouveau disponible pour une session demandée par l’opérateur.

## Mettre à jour un pilote existant

Arrêter le test dans le navigateur, puis l’agent avec Ctrl+C. Sur le VPS, relever avec `./wan.sh status` le port publié vers `8443/tcp`. Conserver cette valeur pour le redémarrage. La compilation laisse le serveur actuel en service.

```bash
cd /srv/weremote
git pull --ff-only
./wan.sh status
./wan.sh prepare
```

Dans PowerShell, revenir dans le dossier du pilote contenant `identity.key`, `identity.crt` et `peer.crt`. Remplacer le nom d’hôte du VPS. La clé privée du poste doit rester sur le poste.

```powershell
$vps = "codex@adresse-du-vps"
scp -P 32133 "${vps}:/srv/weremote/.wan/WeRemote-Mire.zip" .
Get-FileHash .\WeRemote-Mire.zip -Algorithm SHA256
```

Comparer le SHA-256 avec celui affiché sur le VPS. S’ils coïncident, extraire le paquet. Le ZIP contient le certificat public serveur et les programmes. Il préserve les fichiers d’identité locaux.

```powershell
Expand-Archive .\WeRemote-Mire.zip -DestinationPath . -Force
```

Ne pas relancer `init` pour cette mise à jour. Si le certificat du poste a expiré après sept jours, refaire [l’appairage dans un dossier neuf](wan.md#2-créer-lidentité-du-poste).

Redémarrer le serveur de test avec **une seule** des commandes suivantes. Le lien privé change au redémarrage.

| Port choisi | VPS | PowerShell dans le dossier du pilote |
|---|---|---|
| 8443, pour conserver Headscale sur 443 | `WEREMOTE_WAN_PORT=8443 ./wan.sh start` | `.\WeRemote-Mire.exe adresse-du-vps:8443` |
| 443, quand le port est disponible | `./wan.sh start` | `.\WeRemote-Mire.exe adresse-du-vps` |

Si Headscale utilise 443, suivre la [procédure de bascule et de remise en service](wan.md#3-activer-le-serveur) lors d’une fenêtre de test autorisée. Un succès sur 8443 ne vérifie pas le passage sur 443. La console et TURN restent privés. Conserver les [deux redirections SSH](wan.md#5-vérifier-dans-chrome-ou-edge).

## Essai sur le terrain

Utiliser si possible deux postes. L’ordinateur administrateur reste sur un accès stable avec le navigateur et SSH. Seul le Windows de test change de réseau. Si les deux rôles partagent le même PC, le changement de réseau peut également couper SSH. Dans ce cas rétablir les redirections, rouvrir le lien de `./wan.sh link` et vérifier la reconnexion dans la fenêtre de l’agent. Éviter de confondre une perte de SSH avec une panne du poste.

Vérifier que le pare-feu du VPS autorise l’adresse de sortie de chaque réseau testé. Une adresse mobile peut changer. Le programme Windows reste actif quinze minutes au maximum. Chaque session vidéo est limitée à une minute.

| Essai | Manipulation | Résultat attendu |
|---|---|---|
| Référence | Attendre **Agent prêt**, lancer le test puis observer la mire pendant 15 secondes | Codec affiché, DTLS établi, compteur d’images en hausse, deux canaux et pong |
| 4G ou 5G | Sur le poste de test, passer au partage de connexion du téléphone avec les données mobiles actives. Garder l’agent lancé | Retour à **Agent prêt**, puis nouvelle liaison validée |
| Coupure au repos | Sans session, déconnecter le réseau du poste pendant 20 secondes puis le rétablir | **En attente de l’agent** puis **Agent prêt** sans redémarrage du programme |
| Coupure en vidéo | Dans les 10 premières secondes de la mire, déconnecter le réseau du poste pendant 20 secondes puis le rétablir | **Interrompu**, retour à **Agent prêt**, aucune reprise d’image avant **Relancer le test** |
| TCP 443 seul | Utiliser un réseau de test où l’UDP externe est filtré et où TCP 443 est autorisé vers le VPS. Laisser la boucle locale accessible | Nouvelle session validée sur le port 443 |

Attendre jusqu’à 30 secondes après rétablissement du réseau avant de conclure à un échec. La détection utilise des messages de contrôle WebSocket toutes les cinq secondes avec cinq secondes d’attente. La console interroge le serveur toutes les deux secondes entre les sessions. Ces intervalles et les tentatives de reconnexion expliquent les écarts de temps. Un réseau mobile ne garantit pas la présence d’un CGNAT. Un proxy qui interdit WebSocket ou intercepte TLS peut bloquer le pilote, même sur 443.

## Lire le bilan

Cliquer sur **Télécharger le bilan** après chaque série et renommer le fichier en indiquant le réseau et le port testés. Les dix derniers essais restent en mémoire dans l’onglet jusqu’au rechargement. Le fichier JSON est produit localement. Il ne contient ni adresse, ni jeton, ni certificat, ni SDP. Aucun réseau ni type de NAT n’est déduit automatiquement.

- `validatedMs` mesure le temps du lancement jusqu’à la validation de la vidéo et des deux canaux. `durationMs` mesure la durée observée. Ces valeurs ne mesurent pas la durée de reconnexion de l’agent.
- `videoKbps` indique le dernier débit vidéo utile mesuré par le navigateur sur environ une seconde. Il exclut les en-têtes et les surcoûts du relais. `iceRttMs` est le dernier aller-retour mesuré sur la paire ICE, distinct de la latence visuelle. Une valeur indisponible est représentée par `null`.
- `interrupted` décrit une interruption, y compris une coupure volontaire. `validated` indique une session validée puis terminée, `running` une session validée en cours et `stopped` un arrêt avant validation.

## Contrôle automatisé sous Linux

Sur la machine de développement, installer Go, Docker Compose 2.24.4 ou ultérieur, OpenSSL, Python, Chromium et les [dépendances de test](../tests/requirements.txt). Depuis le dépôt, lancer `./autonomous.sh --network-test`.

Le test utilise un projet Compose temporaire, les certificats du laboratoire local et les ports 38787 et 33478 sur la boucle locale. Il n’utilise ni le VPS ni les clés du pilote Windows. L’agent et le serveur occupent deux réseaux Docker distincts. Un intermédiaire de test accepte seulement du TCP sur 443 et transmet le flux TLS au serveur fixe. Le seul UDP nécessaire à la vidéo reste local à chaque extrémité.

L’intermédiaire cesse de transmettre les données sans fermer les sockets et attend que chaque extrémité ferme elle-même sa connexion. Le test vérifie la détection au repos et en vidéo, le retour de l’agent sans redémarrage du conteneur, une nouvelle réservation explicite et le contenu du bilan. Il supprime le projet de test à la fin. Il ne reproduit pas un opérateur mobile, un NAT particulier ni un proxy d’entreprise.
