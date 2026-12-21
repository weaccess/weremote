# Étape 4B — Annuaire multi-tenant et présence Windows

Pour déployer la version actuelle, voir la [console WeRemote](console.md), puis [Inscription graphique et accord local](consentement.md) et [Prise en main](controle.md).

Cette procédure décrit le test de présence en ligne de commande. Il inscrit un profil Windows dans une organisation et signale sa présence toutes les 15 secondes en HTTPS avec certificat client. La commande `weremote online` ne rend pas le poste disponible pour une prise en main.

Le [fork de TailRemote](https://github.com/weaccess/tailremote/tree/weremote) lance uniquement WeRemote. La version officielle reste compilée séparément pour comparaison.

## Déployer sur le VPS

Avec Docker Compose v2, Git et OpenSSL, créer un **nouveau** nom DNS dédié, par exemple `annuaire.weaccess.pro`. Faire pointer son A et, si IPv6 fonctionne, son AAAA vers le VPS. Les exemples utilisent ce nom fictif. Vérifier les ports occupés avant toute action. Le script SQL public d’initialisation doit être lisible dans le conteneur PostgreSQL, y compris si le compte de déploiement utilise un umask restrictif.

```bash
cd /srv/weremote
git pull --ff-only
chmod 644 infrastructure/directory-init.sql
docker ps --format '{{.Names}}  {{.Ports}}'
ss -ltn | grep -E ':(443|8443|9443|28788) ' || true
```

Choisir **une seule** des deux options ci-dessous. Le script `init` crée une fois le fichier privé `.env.directory` avec des mots de passe aléatoires. Le sauvegarder avec la base PostgreSQL et les certificats. Ne pas le publier ni le régénérer pour une mise à jour.

### Option 1 · HTTPS automatique si TCP 443 est disponible

Le client ACME du contrôleur accepte les conditions de Let's Encrypt et demande le certificat à la première connexion par nom DNS. Le défi TLS-ALPN-01 exige que le port public 443 aboutisse directement au contrôleur. Vérifier le DNS et les pare-feu. Laisser le 443 accessible au renouvellement. Ne pas interrompre un autre service pour le test.

```bash
./directory.sh init annuaire.weaccess.pro
./directory.sh start
curl -sS -o /dev/null -w '%{http_code}\n' https://annuaire.weaccess.pro/v1/presence
```

Le code HTTP attendu est `401`, car curl ne présente pas de certificat de poste. La validation TLS doit réussir. Si la première émission prend du temps, réessayer après quelques secondes.

### Option 2 · Port distinct si Headscale occupe déjà le 443

Utiliser un certificat existant correspondant au nom DNS et reconnu par Windows, avec sa chaîne complète et sa clé privée PEM. Par exemple, un certificat obtenu par DNS-01 chez OVH. Remplacer les deux chemins. L'exemple suppose Docker classique sous Linux, avec accès du groupe 10001 aux fichiers montés. Adapter `DIRECTORY_TLS_GID` en cas de mappage de groupes différent.

```bash
./directory.sh init pem
printf '%s\n' 'DIRECTORY_PORT=9443' >> .env.directory
sudo install -d -m 0750 -g 10001 .secrets/directory
sudo install -m 0640 -g 10001 /chemin/fullchain.pem .secrets/directory/server.crt
sudo install -m 0640 -g 10001 /chemin/privkey.pem .secrets/directory/server.key
./directory.sh start
curl -sS -o /dev/null -w '%{http_code}\n' https://annuaire.weaccess.pro:9443/v1/presence
```

Vérifier que TCP 9443 est libre et autorisé. Le résultat attendu est également `401`. Utiliser `annuaire.weaccess.pro:9443` pour l'enrôlement. Après chaque renouvellement PEM, remplacer les fichiers puis exécuter `./directory.sh stop` et `./directory.sh start`. Sur un réseau qui ne laisse sortir que le 443, prévoir une IP dédiée ou un routage TCP par SNI qui conserve le TLS jusqu'au contrôleur. Un reverse proxy HTTP qui termine le TLS empêcherait l'authentification mutuelle.

## Créer les organisations et ouvrir la console

```bash
./directory.sh status
./directory.sh create weaccess
./directory.sh create client-test
```

Chaque commande `create` affiche une clé administrateur distincte, une seule fois. La conserver dans un gestionnaire de secrets. Pour remplacer une clé, exécuter `./directory.sh rotate weaccess`. Cela invalide l'ancienne clé et les invitations en attente de cette organisation. Les postes déjà inscrits restent enregistrés.

L'interface d'administration est publiée exclusivement sur `127.0.0.1:28788` du VPS. Depuis le poste administrateur, conserver ce tunnel ouvert dans PowerShell en adaptant l'adresse. Vérifier l'empreinte SSH connue.

```powershell
ssh -N -o ExitOnForwardFailure=yes -p 32133 -L 28788:127.0.0.1:28788 codex@adresse-du-vps
```

Ouvrir [la console](http://127.0.0.1:28788/) et saisir la clé de l'organisation. **Ne pas donner le compte SSH Docker aux clients.** Il permet d'administrer toutes les organisations. Pendant le pilote, réserver ce tunnel à l'exploitant de confiance. Pour déléguer, prévoir un accès limité au port de la console et une authentification individuelle.

## Inscrire WIN10-TEST

Pour utiliser la fenêtre graphique, télécharger le fichier depuis **Déploiement** et suivre [la procédure graphique](consentement.md#ouvrir-la-fenêtre-weremote). Les étapes suivantes concernent le paquet complet avec le lanceur en ligne de commande.

1. Télécharger l'artefact **tailremote-weremote-windows-x64-unsigned** d'une [compilation réussie](https://github.com/weaccess/weremote/actions/workflows/tailremote-windows.yml). Extraire l'archive dans un dossier de test distinct de l'installation officielle. Dans le dossier contenant `build.json`, vérifier le ZIP intérieur puis l'extraire.

```powershell
$build = Get-Content .\build.json -Raw | ConvertFrom-Json
if ($build.repository -ne "https://github.com/weaccess/tailremote.git") { throw "Édition incorrecte" }
if ((Get-FileHash $build.package -Algorithm SHA256).Hash -ne $build.sha256) { throw "Archive incorrecte" }
Expand-Archive $build.package -DestinationPath .\pilote
Set-Location .\pilote\TailRemote
```

Pour saisir le code dans l’interface de TailRemote, suivre [la procédure graphique](consentement.md#ouvrir-la-fenêtre-weremote). Pour le mode en ligne de commande uniquement, poursuivre ci-dessous.

2. Dans la console, vérifier l'organisation affichée et cliquer sur **Ajouter un poste**. Le code est à usage unique et expire après dix minutes. Le transmettre par un canal de confiance. Fermer la fenêtre masque le code sans l'annuler.
3. Depuis le profil Windows à inscrire, exécuter les commandes ci-dessous une par une. Remplacer le nom du serveur et ajouter le port si nécessaire. Coller le code à l'invite. La saisie dans la console Windows est masquée.

```powershell
.\tailremote.com weremote enroll annuaire.weaccess.pro
.\tailremote.com weremote online
```

4. Vérifier le passage de **Hors ligne** à **En ligne** dans la console, actualisée toutes les dix secondes. Arrêter avec Ctrl+C. Le poste passe hors ligne 45 secondes après son dernier signal, avec jusqu'à dix secondes supplémentaires avant l'actualisation. Pour repartir, relancer uniquement `online` sous le même profil.
5. Se reconnecter avec la clé de `client-test`. Le poste doit être absent. Revenir dans `weaccess` et choisir **Révoquer** pour terminer le test. Le prochain signal est refusé. Pour changer d'organisation ou réinscrire un poste, révoquer d'abord l'ancienne identité, arrêter la commande locale puis exécuter `.\tailremote.com weremote forget` et recommencer avec un nouveau code.

### L’invite disparaît avant la saisie

L’ancienne compilation Windows `dcdfb7a` peut afficher « Code incorrect » dès le lancement. Cette erreur locale précède l’envoi au serveur. Inutile de réinitialiser le contrôleur ou de supprimer une identité. Utiliser le paquet WeRemote corrigé dans un dossier distinct. À l’invite « saisie masquée », coller le code puis valider avec Entrée, même si les caractères restent invisibles.

Pour faire lire le code à PowerShell 5.1 ou plus récent, lancer cette ligne **avant** de copier le code dans la console Web. La commande attend à l’invite PowerShell. Coller le code d’inscription à usage unique, puis valider. Si les dix minutes sont écoulées, en générer un nouveau. Ne jamais coller la clé administrateur dans cette invite.

```powershell
([System.Net.NetworkCredential]::new('', (Read-Host 'Code WeRemote' -AsSecureString))).Password.Trim() | .\tailremote.com weremote enroll annuaire.weaccess.pro
```

Après « Poste enregistré », lancer uniquement `.\tailremote.com weremote online`. En cas de retour HTTP 403, vérifier la validité du code d’inscription et du certificat client.

## Isolation et limites du pilote

- La clé d'administration détermine l'organisation. Le navigateur la garde en mémoire. Seules les empreintes des clés et des codes sont stockées dans PostgreSQL. La création du poste consomme le code dans la même opération SQL. Le client ne fournit aucun identifiant d'organisation.
- Chaque installation par profil utilise une clé privée non exportable du fournisseur cryptographique Windows. Le contrôleur vérifie la possession de la clé par TLS puis reconnaît l'empreinte du certificat. Deux postes peuvent porter le même nom. Le nom Windows est déclaratif. La validité est limitée à un an et au terme du certificat. Le renouvellement est manuel.
- Les signaux de présence utilisent de courtes requêtes HTTPS sortantes. Ils ne maintiennent aucun tunnel de contrôle. Le statut indique une présence récente, sans garantie de disponibilité vidéo. Un arrêt brutal pendant l'enrôlement peut imposer une vérification dans la console avant de révoquer et recommencer.
- Une base partagée, des requêtes filtrées par organisation et un administrateur par organisation suffisent pour ce test fonctionnel. L'exploitant du serveur conserve un accès global. Avant production, prévoir comptes nominatifs, MFA, permissions, audit, limites de débit, sauvegardes testées et essais de charge. La capture native, les autorisations de session et le relais vidéo restent à valider séparément.
- `./directory.sh stop` conserve les volumes. `./directory.sh start` reconstruit et redémarre la pile. L'annuaire est indépendant du pilote de mire. Ne pas utiliser `down -v` sur les données du pilote.

## Tests

`make test` vérifie les protections des routes. `python3 tests/directory.py` lance un projet Compose temporaire isolé sur la boucle locale avec OpenSSL, PostgreSQL, Chromium et Playwright. Il teste deux organisations, la concurrence sur un code, la révocation, la rotation de clé et le redémarrage. Les données de ce test sont supprimées à la fin. Le workflow Windows teste séparément le binaire du fork contre un serveur TLS local temporaire sur une machine GitHub éphémère.
