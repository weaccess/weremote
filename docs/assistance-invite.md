# Dépanner sans compte

**Le technicien génère le code dans son navigateur et le communique au client.** Ni compte, ni organisation, ni inscription dans le parc. Cette option est désactivée par défaut.

## Du code au partage

1. **Technicien** — Ouvrir [Aider sans compte](https://remote.weaccess.pro/assistance/technicien), cliquer sur **Générer un code** et dicter les **huit chiffres** au client. Garder cet onglet ouvert sur le même réseau. Le code est à usage unique et expire après cinq minutes.
2. **Client** — Depuis un appareil non inscrit, ouvrir [Recevoir une assistance](https://remote.weaccess.pro/assistance). Utiliser l’EXE portable sur Windows x64 ou WeRemote Assistance sur Android 8 ou plus récent. Si une protection refuse le fichier, interrompre l’essai et contacter le support.
3. **Client** — Sur Windows, ouvrir **Assistance ponctuelle**. Sur Android, rester sur l’écran d’accueil de l’application. Saisir les huit chiffres et choisir **Vérifier le code**. Le premier appareil qui valide le code le consomme. Aucune image n’est encore partagée.
4. **Client** — L’identité du technicien invité n’est pas vérifiée. Accepter uniquement une aide demandée par vos soins auprès d’un contact connu. Fermer les données sensibles. Sous Windows, **Partager ce PC** autorise l’écran, le clavier et la souris. Sous Android, choisir le guidage ou les gestes dans une application autorisée, puis confirmer le partage d’écran Android.
5. **Technicien** — La visionneuse s’ouvre dans le même onglet après accord. Le client peut refuser ou arrêter à tout moment depuis la fenêtre d’assistance Windows ou la notification Android. Le technicien peut aussi terminer la session. Durée maximale de 20 minutes. Pour reprendre après l’arrêt, générer un nouveau code et recueillir un nouvel accord.

Une erreur de destinataire, un changement d’IP ou une fermeture d’onglet impose de recommencer. Ce mode ne donne aucun accès au parc, au déverrouillage, au son ou au presse-papiers. Il ne configure aucun accès permanent.

### Si le technicien dispose déjà d’un compte

Le parcours précédent reste disponible. Sur l’appareil non inscrit, choisir **Obtenir mon code** sur Windows ou **Obtenir mon code invité** sur Android et dicter les **neuf chiffres** au technicien connecté à **Assistance ponctuelle → Demander l’accès**. Vérifier son adresse e-mail avant de partager. Ce code et les invitations de déploiement ne sont pas utilisables dans la console sans compte.

## Activer le pilote sur le VPS

Prévoir une interruption du contrôleur et sauvegarder la configuration et la base. Le [port partagé](port-partage.md) doit déjà fonctionner. **L’activation rend les téléchargements publics et permet à tout visiteur de proposer son aide.** Réserver les essais aux personnes informées. Avant une diffusion aux clients, signer Windows, traiter le signalement Play Protect et privilégier le [test fermé Google Play](google-play/README.md).

```sh
cd /srv/weremote
git pull --ff-only
nano .env.directory
```

Ajouter ou modifier ces lignes sans doublon. Conserver `DIRECTORY_ALLOWED_CIDRS` pour l’administration et laisser le lien Play désactivé jusqu’à validation de la publication.

```dotenv
DIRECTORY_GUESTS=true
DIRECTORY_GUEST_TECHNICIANS=true
DIRECTORY_ANDROID_PLAY=false
```

Configurer de préférence le widget Turnstile sur le domaine de la console. Quand les deux clés `DIRECTORY_TURNSTILE_SITE_KEY` et `DIRECTORY_TURNSTILE_SECRET` sont présentes, chaque création de code invité dans le navigateur exige un jeton valide pour l’action `assistance`, même avec les inscriptions fermées. Sans ces clés, les limites de fréquence seules s’appliquent.

```sh
./directory.sh start
./directory.sh status
curl -fsSI https://remote.weaccess.pro/assistance
curl -fsSI https://remote.weaccess.pro/assistance/technicien
curl -fsSI https://remote.weaccess.pro/confidentialite
```

Hors réseau autorisé, les trois pages doivent répondre 200, la racine et les API de gestion 403. Tester dans un navigateur privé via une autre connexion. Vérifier le refus local, l’annulation, la fin de session et le rejet d’un code réutilisé sur chaque plateforme. Le parc doit rester inchangé.

**Retour arrière** — passer `DIRECTORY_GUEST_TECHNICIANS=false` puis relancer `./directory.sh start`. Les demandes en mémoire disparaissent au redémarrage. Pour fermer aussi les téléchargements et le parcours avec opérateur connecté, passer `DIRECTORY_GUESTS=false`. La page de confidentialité devient alors inaccessible de l’extérieur. Garantir sa disponibilité permanente avant de référencer son URL dans une boutique.

## Architecture et limites

- Le [contrôleur](../cmd/directory/visitor.go) génère le code aléatoire et vérifie son unicité parmi les invitations disponibles. Le navigateur conserve un ticket de 256 bits en mémoire dans l’onglet, associé à un cookie de session sécurisé HttpOnly et à l’adresse IP de la connexion. Le logiciel reçoit son propre secret de 256 bits après la saisie. Les secrets ne figurent pas dans les URL.
- L’offre expire si le navigateur ne donne plus signe de vie pendant 30 secondes. Après la saisie du code, le délai de confirmation est de deux minutes. Le contrôleur limite la création à 4 offres par IP et 40 au total par minute, avec 3 demandes simultanées par IP et 32 au total. La validation est limitée à 6 essais par IP et 60 au total par minute. Les compteurs et les offres sont locaux au processus.
- Aucune association avec un site, un groupe ou une organisation. Les événements sans compte sont consignés dans les journaux du contrôleur et peuvent contenir l’adresse IP du technicien. Les événements du parcours avec compte sont aussi conservés en base pendant 30 jours. Aucun ajout à l’historique des postes.
- Le navigateur utilise le domaine Web. Les logiciels ouvrent des connexions sortantes HTTPS et WSS vers le domaine des agents. Pour Windows, le relais TURN sur TLS accepte temporairement l’IP du technicien pendant l’intervention et exige les identifiants de cette session. Chaque onglet permet une intervention distincte. La [limite de sessions anonymes](licences.md) est de cinq par défaut, sous réserve des limites par IP et de la capacité globale.
- Le bouton Google Play et le QR public pointent vers `pro.weaccess.assist` uniquement après activation explicite de `DIRECTORY_ANDROID_PLAY=true`. Le téléchargement direct reste disponible. L’APK intégré vise `directory.remote.weaccess.pro`. Pour un autre domaine, adapter les paramètres de compilation et les liens de confidentialité avant diffusion.
