# Alertes Firebase pour les téléphones du cloud

Depuis Android 0.9.0, les alertes sont facultatives. La même version signée fonctionne sur site, avec ou sans les services Google Play. Une installation privée ne demande aucune configuration Firebase. Une panne de Firebase laisse la liaison HTTPS disponible.

## Présence et demandes

| Situation | Comportement |
|---|---|
| Téléphone en écoute | L’échange HTTPS authentifié par certificat continue toutes les cinq secondes environ, y compris écran éteint. Après 20 secondes sans renouvellement, le contrôleur indique **Hors ligne**. La console actualise le parc périodiquement. |
| Demande en ligne | Le téléphone récupère la demande par le canal habituel. Si elle reste en attente après sept secondes et que le téléphone est encore éligible, le contrôleur tente une alerte de secours. |
| Hors ligne avec alertes activées | Le bouton **Notifier** demande une alerte. La console attend jusqu’à 45 secondes. Elle ne lance la demande d’accord qu’après réception par le contrôleur d’une nouvelle présence authentifiée avec sa clé temporaire. |
| Alerte acceptée par Google | Le téléphone reste hors ligne jusqu’à sa réponse. Une acceptation par Google ne prouve ni la livraison ni l’accord du client. L’action **Arrêter** annule l’attente dans la console. Une alerte déjà transmise peut encore apparaître. |
| Téléphone sans les services Google Play, APK pilote, serveur sur site ou option refusée | Le même mécanisme HTTPS et la même confirmation locale s’appliquent. |

Seuls les administrateurs autorisés de l’organisation, avec adresse vérifiée, peuvent demander l’assistance Android. Les restrictions réseau et les plafonds de sessions continuent de s’appliquer. La notification ne réserve aucune session. Aucune capture d’écran ou du microphone ne commence automatiquement.

## 1. Configurer Firebase

1. Dans la [console Firebase](https://console.firebase.google.com/), créer un projet dédié ou sélectionner le projet WeRemote. Google Analytics est inutile pour cette fonction.
2. Dans **Paramètres du projet → Général → Vos applications**, ajouter une application Android de nom de paquet exact `pro.weaccess.assist`. Télécharger son fichier `google-services.json`. Le pilote `pro.weaccess.assist.pilot` sert aux essais hors Firebase. Aucune clé de signature Android n’est à envoyer à Firebase pour FCM.
3. Dans **Paramètres du projet → Cloud Messaging**, vérifier que **Firebase Cloud Messaging API (HTTP v1)** est activée. Si nécessaire, activer [l’API dans Google Cloud](https://console.cloud.google.com/apis/library/fcm.googleapis.com) pour ce même projet.
4. Dans [Google Cloud → IAM et administration → Comptes de service](https://console.cloud.google.com/iam-admin/serviceaccounts), créer `weremote-fcm` dans le même projet. Lui attribuer, dans IAM, le rôle **Firebase Cloud Messaging API Admin** (`roles/firebasecloudmessaging.admin`). Pour restreindre davantage les droits, utiliser un rôle personnalisé limité à `cloudmessaging.messages.create` si disponible. Aucun rôle propriétaire ou éditeur n’est nécessaire.
5. Pour ce seul compte de service, choisir **Clés → Ajouter une clé → Créer une clé → JSON**. Enregistrer sous `service-account.json`. Ce fichier contient la **clé privée**. Ne jamais le joindre à un message, le mettre dans Git, l’APK ou GitHub Actions. Si la création de clés est interdite par l’organisation Google, ce mode de déploiement nécessite une autre méthode d’authentification côté serveur.
6. Si la clé API de l’application Android est restreinte, vérifier le paquet, l’empreinte SHA-1 du certificat de diffusion et l’accès aux API Firebase requises, notamment Firebase Installations. La clé API Android est destinée au client. Le compte de service reste exclusivement sur le contrôleur.

Le contrôleur fournit au téléphone inscrit les quatre paramètres publics nécessaires. Les domaines sont limités à `remote.weaccess.pro` et `directory.remote.weaccess.pro` en HTTPS sur le port 443. La saisie d’un autre serveur dans une invitation ne permet pas de récupérer le jeton du cloud. Aucune recompilation par client ni changement DNS. Le VPS doit pouvoir joindre `oauth2.googleapis.com` et `fcm.googleapis.com` en HTTPS sortant.

## 2. Déposer les deux fichiers sur le VPS

Avec le compte qui gère Docker Compose, créer un répertoire privé hors du dépôt. Le répertoire parent reste accessible à ce compte uniquement. Le conteneur lit le sous-répertoire par le groupe supplémentaire configuré plus bas.

```sh
umask 077
install -d -m 700 "$HOME/.weremote-cloud"
install -d -m 750 "$HOME/.weremote-cloud/firebase"
```

Depuis le dossier contenant les deux fichiers sur le poste local, adapter le nom du serveur SSH et le port.

```sh
scp -P 32133 google-services.json service-account.json codex@VPS:.weremote-cloud/firebase/
```

Sur le VPS, après avoir attendu la fin des interventions, récupérer la mise à jour et vérifier les fichiers. Utiliser le même compte pour les commandes suivantes.

```sh
cd /srv/weremote
git pull --ff-only
export DIRECTORY_FIREBASE_DIR="$HOME/.weremote-cloud/firebase"
export DIRECTORY_FIREBASE_GID="$(id -g)"
chgrp "$DIRECTORY_FIREBASE_GID" "$DIRECTORY_FIREBASE_DIR" "$DIRECTORY_FIREBASE_DIR/"*.json
chmod 750 "$DIRECTORY_FIREBASE_DIR"
chmod 640 "$DIRECTORY_FIREBASE_DIR/google-services.json" "$DIRECTORY_FIREBASE_DIR/service-account.json"
./directory.sh firebase-check
```

Le contrôle lit les fichiers depuis le conteneur, vérifie le projet et le paquet, puis appelle FCM en mode `validate_only` avec un sujet de test. Il ne contacte aucun téléphone. Il ne modifie ni la base ni le contrôleur actif. En cas d’erreur, vérifier les permissions, l’horloge du VPS, l’API activée et le rôle du compte de service.

## 3. Activer après le succès du contrôle

Dans la même session SSH, mémoriser uniquement le chemin et le numéro de groupe. Le montage est en lecture seule. La commande suivante remplace ces deux paramètres s’ils existent déjà.

```sh
cd /srv/weremote
(
  set -eu
  : "${DIRECTORY_FIREBASE_DIR:?}" "${DIRECTORY_FIREBASE_GID:?}"
  ./directory.sh firebase-check
  sed -i '/^DIRECTORY_FIREBASE_\(DIR\|GID\)=/d' .env.directory
  printf '\nDIRECTORY_FIREBASE_DIR=%s\nDIRECTORY_FIREBASE_GID=%s\n' \
    "$DIRECTORY_FIREBASE_DIR" "$DIRECTORY_FIREBASE_GID" >> .env.directory
  ./directory.sh start
  ./directory.sh status
)
```

## 4. Tester sur un téléphone

1. Dans **Déploiement → Android**, installer l’APK de diffusion signé 0.9.0 ou ultérieur. Conserver l’inscription lors de la mise à jour de la version de diffusion. Le paquet pilote distinct ne propose pas cette option.
2. Sur un téléphone inscrit au cloud, activer les demandes en arrière-plan, autoriser les notifications, puis cocher **Alertes Firebase en complément de l’annuaire**. Lire la confirmation et choisir **Activer**. L’option peut prendre un échange HTTPS avant d’apparaître. Elle reste facultative.
3. Éteindre l’écran deux minutes. Si l’annuaire répond, le poste doit rester en ligne. Tester une demande ordinaire, vérifier l’identité du technicien et refuser ou accepter sur le téléphone. La voie normale peut suffire sans aucun envoi à Google.
4. Pour tester une alerte, passer temporairement le téléphone en mode avion et attendre le statut **Hors ligne**. Cliquer sur **Notifier**. Vérifier que le statut ne passe pas à **En ligne** avant une réponse réelle. Rétablir le réseau dans les 30 secondes, ouvrir la notification si nécessaire et vérifier la demande d’accord. La reconnexion HTTPS peut arriver avant l’alerte. Le journal **Notification Android transmise** atteste uniquement l’acceptation par FCM.
5. Répéter en laissant le téléphone hors réseau. Après 45 secondes la console doit revenir au parc sans démarrer de session. Décocher les alertes et contrôler que le fonctionnement HTTPS persiste.

## Données, limites et retrait

- Le contrôleur conserve le jeton de livraison en mémoire. La route est utilisable pendant au plus 24 heures après le dernier renouvellement. Le nettoyage est horaire. Un redémarrage du contrôleur oublie toutes les routes jusqu’au prochain contact du téléphone. La révocation interdit tout nouvel envoi. Un jeton rejeté comme expiré est écarté.
- L’alerte de 30 secondes contient un type d’événement et un identifiant aléatoire lié à l’option. Ni identifiant du technicien, ni organisation, ni code, ni clé de session, ni vidéo ne transitent par Firebase. Google traite les identifiants techniques, l’adresse IP et les métadonnées nécessaires au service. Les demandes sont limitées à une alerte par minute et par téléphone et six tentatives manuelles par minute et par compte.
- Les restrictions Android, un arrêt forcé, un blocage des notifications ou une interruption de réseau peuvent empêcher la livraison. Le délai de cinq secondes est maintenu. Cette version privilégie la fiabilité du statut et ne réduit donc pas le trafic de présence.
- Pour arrêter les alertes sur le téléphone, décocher l’option ou désactiver la réception en arrière-plan. Pour désactiver le canal sur le VPS, retirer les deux lignes `DIRECTORY_FIREBASE_DIR` et `DIRECTORY_FIREBASE_GID` de `.env.directory`, exécuter `unset DIRECTORY_FIREBASE_DIR DIRECTORY_FIREBASE_GID` puis `./directory.sh start` hors intervention. Révoquer la clé inutilisée dans Google Cloud.
- Pour renouveler la clé du compte de service, installer sa remplaçante, rétablir les permissions, relancer le contrôle, redéployer puis révoquer l’ancienne clé.

Références Google — [Authentification serveur](https://firebase.google.com/docs/cloud-messaging/auth-server) · [API v1 et validation](https://firebase.google.com/docs/reference/fcm/rest/v1/projects.messages/send) · [Priorité des messages Android](https://firebase.google.com/docs/cloud-messaging/android-message-priority) · [Confidentialité](https://firebase.google.com/support/privacy)
