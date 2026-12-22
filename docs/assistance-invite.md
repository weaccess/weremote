# Recevoir une assistance sans compte

Un client non inscrit télécharge WeRemote, demande un code sur son appareil et le dicte à la personne chargée du dépannage. Aucune organisation à saisir, aucun appareil ajouté à l’inventaire. Le technicien se connecte à sa console habituelle.

## Déroulement

1. Le client ouvre **https://remote.weaccess.pro/assistance** depuis l’appareil à dépanner. Sur ordinateur, un QR code propose aussi le téléchargement Android. Si une protection refuse le fichier, interrompre l’essai et conserver cette protection.
2. Sur un PC Windows x64, lancer **WeRemote.exe**, puis choisir **Assistance ponctuelle** dans le panneau WeRemote. Sur Android 8 ou plus récent, ouvrir **WeRemote Assistance → Obtenir mon code invité**. Garder la fenêtre ouverte. L’option est prévue pour un appareil non inscrit.
3. Le client dicte les **neuf chiffres** au technicien qu’il a contacté. Le technicien ouvre **Assistance ponctuelle** dans le menu de la console, saisit les chiffres puis choisit **Demander l’accès**.
4. Le client vérifie l’adresse du technicien avec lui. Sous Windows, **Partager ce PC** autorise l’écran, le clavier et la souris. Sous Android, choisir la lecture seule avec guidage ou les gestes dans une application autorisée, puis confirmer le partage d’écran Android. Fermer les données sensibles avant le partage.
5. Le client peut refuser ou arrêter à tout moment. Fermer la fenêtre d’assistance Windows ou utiliser la notification Android. L’opérateur peut aussi terminer la session. Durée maximale de 20 minutes. Un nouvel accès demande un nouveau code et un nouvel accord.

Un code est valable cinq minutes au maximum. La première demande le consomme. Si l’interlocuteur affiché est inattendu, refuser et contacter le support par un canal connu. Aucun accès permanent, identifiant d’appareil, service Windows, déverrouillage, son ou presse-papiers ne sont activés par cette procédure.

## Activer le pilote sur le VPS

Prévoir une interruption du contrôleur et sauvegarder la configuration et la base. Le [port partagé](port-partage.md) doit déjà fonctionner. **Cette option rend publics l’EXE portable non signé et l’APK servi par le contrôleur**. Elle est désactivée par défaut. Réserver les essais aux personnes informées. Pour une diffusion à des clients, signer Windows, traiter le signalement Play Protect et privilégier le [test fermé Google Play](google-play/README.md).

```sh
cd /srv/weremote
git pull --ff-only
nano .env.directory
```

Ajouter ou modifier ces lignes en gardant les réseaux d’administration existants dans `DIRECTORY_ALLOWED_CIDRS`.

```dotenv
DIRECTORY_GUESTS=true
DIRECTORY_ANDROID_PLAY=false
```

Si le déploiement utilise un [APK signé durablement](android.md#signer-la-version-de-diffusion), préparer la nouvelle version avec la même clé avant de relancer. Conserver les empreintes configurées.

```sh
./directory.sh start
./directory.sh status
curl -fsSI https://remote.weaccess.pro/assistance
curl -fsSI https://remote.weaccess.pro/confidentialite
```

Hors réseau autorisé, les deux pages doivent répondre 200, la racine et les API de gestion 403. Le relais doit refuser la négociation TLS. Vérifier depuis un accès mobile que le portail et les téléchargements fonctionnent sans cookie. Tester refus, annulation et fin de session sur chaque plateforme, puis vérifier que le parc n’a pas changé.

**Retour arrière** — repasser `DIRECTORY_GUESTS=false` puis relancer `./directory.sh start`. Les codes en mémoire disparaissent au redémarrage. La page de confidentialité devient aussi inaccessible de l’extérieur. Garantir sa disponibilité permanente avant de référencer son URL dans une boutique.

## Architecture et limites

- Le [contrôleur](../cmd/directory/guest.go) produit aléatoirement le numéro à la demande du logiciel et vérifie son unicité parmi les invitations disponibles. Les deux clients utilisent le même service. Le portail public ne produit et ne reçoit aucun code de session.
- L’application garde un secret temporaire de 256 bits distinct du code. L’opérateur reçoit son propre ticket, lié à son compte et à sa session Web. Ces secrets sont transportés en en-tête ou sur le canal sécurisé, hors URL. Le numéro seul permet de demander une intervention. Il ne chiffre pas la session et n’accorde aucun accès.
- L’offre reste en mémoire. Sans interrogation pendant 20 secondes en attente de demande, elle expire. Après la demande, le délai de réponse est de deux minutes. Le contrôleur limite la création à 10 offres par IP et 100 au total par minute. Les tentatives de saisie sont limitées à 6 par compte, 18 par IP et 90 au total par minute. Les compteurs en mémoire sont locaux au processus.
- Aucune association avec un site, un groupe ou une organisation. Tout opérateur connecté, y compris un technicien de site, peut demander un dépannage invité. Sa portée dans le parc ne change pas. Le journal de sécurité conserve les événements du compte de l’opérateur pendant 30 jours. L’assistance invitée n’ajoute aucune ligne à l’historique des postes.
- Le navigateur utilise le domaine Web. Les logiciels établissent leurs connexions sortantes sur le domaine des agents en HTTPS et WSS. Le port 443 et les noms existants suffisent. Le service reste limité à **une intervention simultanée par contrôleur**.
- Le bouton Google Play et le QR public pointent vers `pro.weaccess.assist` uniquement après activation explicite de `DIRECTORY_ANDROID_PLAY=true`. Le téléchargement direct reste disponible. L’APK intégré vise `directory.remote.weaccess.pro`. Pour un autre domaine, adapter les paramètres de compilation et les liens de confidentialité avant diffusion.
