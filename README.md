# WeRemote

WeRemote permet de gérer un parc de PC Windows x64 et de prendre la main depuis Chrome ou Edge. L’agent utilise le moteur WebRTC de [TailRemote](https://github.com/LewisOrton/tailremote) sans dépendre de Tailscale ni de Headscale.

> **Accès restreint par défaut** · Consulter le [guide d’exploitation](docs/exploitation.md) et la [revue de sécurité](docs/securite-console.md) avant toute ouverture. Le client Windows reste non signé.

## Fonctionnalités

- **[Sessions simultanées et licences](docs/licences.md)** — **1 utilisateur, 10 appareils enregistrés et 1 intervention simultanée par organisation gratuite**, Windows et Android confondus. Les licences signées, vérifiables hors ligne, permettent de fixer les plafonds d’utilisateurs, d’appareils et de sessions. [Générateur Windows x64 et commande PowerShell](tools/weremote-license/).
- **Annuaire multi-tenant** — alias, site et groupe dès l’inscription, favoris, présence et historique des interventions. Interface en français et anglais, thèmes clair et sombre.
- **Comptes** — invitations par e-mail, rôles propriétaire, administrateur et technicien, [filtrage IPv4 et IPv6 par organisation](docs/comptes.md#accès-réseau-par-organisation), double authentification par application ou e-mail, passkeys, [récupération et codes de secours](docs/comptes.md#récupérer-son-accès). Le propriétaire est prévenu à l’activation d’un membre.
- **Sécurité** — opérateur authentifié identifié sur Windows et Android, blocage des adresses jetables à l’inscription, HTTPS automatique, limitation des tentatives, journal par organisation et Cloudflare Turnstile pour les inscriptions libres en HTTPS.
- **Prise en main** — accord local avec code unique ou mot de passe permanent activé sur le poste. Sélection d’écran, zoom, son et presse-papiers texte sur autorisation.
- **Client Windows** — version portable ou [MSI avec service Windows](docs/windows-service.md). Le MSI crée des raccourcis WeRemote sur le bureau et dans le menu Démarrer. Une seule fiche par poste et reprise automatique du bureau après déverrouillage. [Synchronisation automatique de l’EXE et du MSI sur le VPS](docs/mises-a-jour.md#synchronisation-windows-sur-le-vps), installation manuelle sur les postes.
- **[Assistance Android 8.0+](docs/android.md)** — [téléchargement de l’APK par QR code](docs/android.md#installer-lapplication-par-qr-code), inscription par QR ou code, demandes en arrière-plan, assistance ponctuelle par code à neuf chiffres, vidéo adaptative H.265 ou H.264, pointeur visuel et [appel vocal facultatif](docs/android.md#parler-pendant-le-partage). Le client garde la main sur le téléphone. [Signature et mise à jour automatique de l’APK sur le VPS](docs/signature-android.md) ou [signature locale](docs/android.md#signer-la-version-de-diffusion) pour mettre à jour l’application sans réinscrire le téléphone.
- **Vidéo Windows** — TailRTC, H.265 en priorité avec repli H.264. Connexion sortante depuis Windows, sans ouverture de port sur le poste.

## Téléchargements et nouveautés

[Versions sur GitHub](https://github.com/weaccess/weremote/releases) · [Historique des clients](CHANGELOG.md)

Le client Windows x64 est proposé en **préversion non signée**. Le fichier `WeRemote.exe` est portable et `WeRemote-x64.msi` installe le service Windows. Vérifier les empreintes avec `WeRemote-SHA256SUMS`. Les APK Android sont signés.

Un seul service Docker [`sync`](docs/mises-a-jour.md#synchronisation-des-clients) actualise les téléchargements Android et Windows activés. Utiliser `./directory.sh sync-status` pour voir les deux versions.

## Déploiement

Le contrôleur Go et PostgreSQL 17 se déploient avec Docker Compose, sur un VPS ou sur site. [PostgreSQL peut être hébergé séparément](docs/port-partage.md#postgresql-sur-un-serveur-dédié). Le [pilote HTTPS](docs/port-partage.md) partage une IPv4 et le port TCP 443 entre trois noms grâce au SNI.

| Nom DNS | Usage | Transport |
| --- | --- | --- |
| `remote.weaccess.pro` | Console des opérateurs | HTTPS |
| `directory.remote.weaccess.pro` | Appareils Windows et Android | HTTPS et WSS, certificat par appareil ou invitation Android ponctuelle |
| `relay.remote.weaccess.pro` | Relais WebRTC du navigateur | TURN sur TLS, identifiants par session |

**[Clients communs au cloud et aux installations sur site](docs/port-partage.md#clients-communs-au-cloud-et-aux-installations-sur-site)** — Le QR Android ou le code Windows configure l’annuaire du client. Le même APK et le même MSI fonctionnent sur chaque domaine.

1. [Installer le contrôleur en mode privé](docs/annuaire.md) et [configurer le SMTP et le compte propriétaire](docs/comptes.md).
2. [Activer le port partagé](docs/port-partage.md) ou conserver le tunnel SSH.
3. [Vérifier le serveur, sauvegarder et superviser](docs/exploitation.md). Le mode public sur invitation et les inscriptions libres avec Turnstile sont configurables séparément.
4. Dans [**Administration → Déploiement**](docs/console.md#déploiement), choisir **Windows** pour [inscrire un poste](docs/consentement.md) et [ouvrir une session](docs/controle.md#poste-windows), ou **Android** pour [inscrire ou dépanner un téléphone](docs/android.md).

## Développement

[Guide Android](docs/android.md) · [Alertes Firebase](docs/firebase.md) · [Guide de la console](docs/console.md) · [Branche Windows](https://github.com/weaccess/tailremote/tree/weremote) · [Intégration de TailRemote 2.6.2](docs/tailremote-2.6.2.md) · [Suivi automatique de TailRemote](docs/suivi-tailremote.md) · [Tests et laboratoires](docs/laboratoires.md)

WeRemote intègre des composants de **TailRemote v2.6.2** (AGPL-3.0) et **Pion TURN** (MIT). Voir les [licences et attributions](docs/laboratoires.md#licences-des-composants).
