# Pilote de prise en main depuis l’annuaire

Ce POC permet à une personne devant un PC Windows x64 inscrit d’autoriser le partage de ses écrans, du clavier et de la souris. Ouvrir chaque intervention dans un onglet distinct, dans la limite des [places disponibles](licences.md). La prise en main s’arrête au plus tard à l’expiration de la session Web de quatre heures. Le code à usage unique reste valable 60 secondes. Utiliser un poste de test, une session Windows interactive non élevée et un opérateur identifié de vive voix. Chaque opérateur utilise un [compte individuel](comptes.md).

En [mode HTTPS sur une IP](port-partage.md), ouvrir la console sur `https://remote.weaccess.pro` puis aller directement à [Poste Windows](#poste-windows). Les deux sections suivantes concernent le mode privé par tunnel SSH.

## Mettre à jour le contrôleur existant

Sauvegarder la configuration et la base avant la mise à jour. [Configurer le SMTP et préparer la migration des comptes](comptes.md) avant de relancer le service. Conserver les volumes et sauvegarder à nouveau `.env.directory` après le démarrage pour conserver la clé de chiffrement des secrets TOTP. Sur le VPS, lancer les commandes suivantes.

```bash
cd /srv/weremote
git pull --ff-only
./directory.sh start
./directory.sh status
```

Le schéma est complété au démarrage. Aucun changement de DNS ou de certificat n’est nécessaire. Le port 443 conserve le HTTPS avec certificat client et accepte le WebSocket sortant du poste. La console et TURN/TCP restent publiés sur la boucle locale du VPS. Ne pas ouvrir les ports 28788 et 28789 sur Internet.

## Poste administrateur

Remplacer le tunnel SSH précédent par un tunnel avec deux redirections. Conserver cette console ouverte pendant le test. Adapter l’hôte et le port SSH à l’installation.

```powershell
ssh -N -o ExitOnForwardFailure=yes -p 32133 -L 28788:127.0.0.1:28788 -L 28789:127.0.0.1:28789 codex@adresse-du-vps
```

Si le tunnel 28788 est déjà actif, ajouter uniquement la redirection 28789 dans une seconde connexion. Le navigateur doit toujours joindre TURN sur 127.0.0.1:28789. Le point d’écoute est permanent. Le relais ferme les connexions en l’absence de partage et exige les identifiants propres à chaque intervention.

## Poste Windows

1. Dans la [console](console.md), ouvrir **Déploiement**, puis télécharger **WeRemote.exe**. Quitter les deux anciennes icônes de notification si elles sont encore présentes. Conserver l’exécutable dans un dossier réservé au profil Windows.
2. Depuis le même profil Windows, lancer le nouvel exécutable. Conserver l’identité existante. Activer l’interrupteur **WeRemote** si nécessaire. Attendre **Prêt** et vérifier l’organisation. Un nouveau poste doit d’abord [s’inscrire](consentement.md).
3. Dans Chrome ou Edge, actualiser la console (HTTPS ou [tunnel local](http://localhost:28788/)) avec Ctrl+F5. Vérifier l’organisation et le poste, puis choisir **Se connecter** ou **Code unique**. Si seul **Test d’accord** apparaît, vérifier la disponibilité et la mise à jour des deux côtés.
4. Sur Windows, vérifier qui demande la prise en main. **Partager** donne accès à tous les écrans, au clavier et à la souris. Si besoin, cocher séparément **Partager le son du PC** et **Partager le presse-papiers (texte)** avant de cliquer. Les deux options sont désactivées par défaut. Refuser toute demande inattendue.
5. Lire à l’administrateur les six caractères affichés sur Windows, par exemple `ABC-123`. Laisser le panneau ouvert jusqu’à la validation du code. Dans l’onglet à l’origine de la demande, saisir le code dans les 60 secondes et cliquer sur **Valider et ouvrir**. Une tentative incorrecte annule la demande.
6. Cliquer dans l’image pour prendre la main et tester la saisie dans le Bloc-notes. Échap libère le clavier. Tester **Retirer** côté poste puis, avec une nouvelle demande, **Arrêter** côté navigateur. Vérifier l’arrêt du flux. Une coupure, un rechargement de page ou une session expirée nécessitent une nouvelle demande.

Une fois le partage établi, **Réduire (–)** range la fenêtre dans la barre des tâches et **×** la masque dans la zone de notification. La prise en main continue dans les deux cas. Pour l’arrêter, utiliser **Retirer** ou choisir **Arrêter le partage** dans le menu de l’icône WeRemote. Une demande en attente d’accord est refusée si on ferme le panneau.

Les codes d’inscription et du **Test d’accord** continuent de partir de la console. **Test d’accord** ne démarre aucune prise en main.

## Autoriser l’accès par mot de passe

Ce mode facultatif s’adresse aux postes dont le propriétaire autorise à l’avance la prise en main. L’accès nécessite à la fois une session Web valide dans la bonne organisation et le mot de passe de ce poste. Choisir un mot de passe unique, de préférence généré par un gestionnaire. Éviter de réutiliser un mot de passe Windows.

La console demande le mot de passe du poste à chaque intervention, sans redemander le second facteur pendant la session Web. Le propriétaire et les administrateurs peuvent accéder aux PC verrouillés de leur organisation. Les techniciens peuvent le faire sur les PC de leur site, dans le groupe qui leur est attribué si leur accès est restreint à un groupe. Le [déverrouillage à distance](windows-service.md) doit être activé sur le PC et Windows demande ses propres identifiants.

1. Sur le poste, arrêter tout partage et désactiver l’interrupteur **WeRemote**. Dans le panneau, saisir deux fois le mot de passe puis cliquer sur **Autoriser l’accès**. Il faut entre 14 et 64 caractères ASCII imprimables sans espace, dont au moins une lettre et un chiffre.
2. Réactiver l’interrupteur **WeRemote**. Dès que le poste indique **Prêt**, choisir sur le PC les options **Partager le son du PC** et **Presse-papiers (texte)**. Elles sont indépendantes et décochées par défaut, y compris pour un mot de passe déjà configuré avant la mise à jour. Pour modifier ce choix, revenir sur ce panneau entre deux interventions.
3. Dans l’annuaire, ouvrir **Mot de passe**, vérifier le poste et saisir son mot de passe. Le panneau Windows réapparaît avec l’indicateur de partage et **Retirer**. Les autorisations sont figées pendant l’intervention. Dans la barre du lecteur, activer **Son** pour écouter le PC ou utiliser **Texte** pour transférer du texte.
4. Pour interrompre le partage, utiliser **Retirer**, le menu de l’icône ou l’interrupteur de disponibilité. Pour retirer l’autorisation des prochaines connexions, couper la disponibilité et choisir **Supprimer**. **Remplacer** change le mot de passe. Vérifier la confirmation avant de réactiver l’interrupteur.

Depuis WeRemote Windows 2.6.66, le profil local mémorise ces choix pour les prochaines connexions par mot de passe, même après redémarrage. Remplacer ou supprimer le mot de passe efface les deux choix. Une session par **Code unique** demande ses propres autorisations. L’écran de verrouillage ne partage jamais le son ni le presse-papiers. Après déverrouillage, le bureau reprend avec les choix du profil.

Seul le poste inscrit peut configurer ce mode via son certificat client. Le contrôleur traite le mot de passe à travers les canaux protégés (HTTPS mutuel pour le poste et HTTPS ou tunnel SSH pour la console). PostgreSQL conserve une empreinte bcrypt de coût 12 et un identifiant de configuration. Le profil Windows conserve cet identifiant et vérifie sa concordance avant de partager. Une fois la disponibilité activée avec ce mot de passe, le programme la rétablit à la prochaine ouverture. L’interrupteur désactivé suspend cette reprise. Le mot de passe reste configuré jusqu’à sa suppression ou son remplacement. Le contrôleur espace les tentatives de cinq secondes par poste. Une révocation efface la configuration côté contrôleur.

Cocher **Lancer au démarrage** pour ouvrir WeRemote à la connexion de l’utilisateur Windows, ou le relancer manuellement avec le même compte. Le dernier choix de disponibilité est conservé même sans mot de passe permanent. Chaque nouvelle prise en main par code exige toujours un accord sur le poste. Cette version fonctionne dans une session Windows interactive. Elle ne permet pas de se connecter avant l’ouverture de session Windows.

## Qualité et commandes du lecteur

Pendant la prise en main Windows, ouvrir **Affichage → Qualité vidéo**, au-dessus de **Échelle**. À partir du client WeRemote **2.6.72**, le poste applique le profil et confirme le changement sans reconnexion. La session conserve le moniteur sélectionné, le zoom et le réglage TailVision. Pour comparer la netteté du texte, choisir **Définition native**, puis **Échelle → 100 % · Pixels réels**.

La console utilise **Automatique** au chargement de la page. Elle garde le choix pour les prochaines connexions dans cette page. Si le poste ne confirme pas le changement, le lecteur signale le problème et réaffiche le dernier profil confirmé. Avec un ancien client, un message indique que la sélection prendra effet à la prochaine connexion.

| Profil | Définition demandée | Débit vidéo maximal |
| --- | --- | --- |
| Automatique | Limites de l’écran du technicien en pixels physiques, relevées si nécessaire à 2 560 × 1 440 en paysage ou 1 440 × 2 560 en portrait | 50 Mbit/s |
| Définition native | Taille de l’écran distant dans les limites du codec | 50 Mbit/s |
| Économique | Jusqu’à 1920 × 1080 | 4 Mbit/s |

Sur un petit écran, **Automatique** conserve des détails pour le zoom. Par exemple, un technicien sur un portable de 1 366 × 768 peut recevoir les 1 920 × 1 080 pixels du bureau distant. Le lecteur réduit l’image pour l’afficher en entier et utilise les pixels reçus lorsqu’on agrandit la vue. La capture ne dépasse jamais la définition du poste distant. Une définition plus élevée peut augmenter le débit et la charge de décodage.

TailRemote ajuste le débit avec une cible de 30 images/s. Le lecteur privilégie H.265 avec repli H.264. La définition réelle dépend de la source et des capacités de décodage. Si l’image saccade, essayer **Économique**. En l’absence d’image, vérifier l’accès au relais (TURN/TLS ou tunnel 28789) et la disponibilité de l’écran Windows.

En plein écran, remonter la souris en haut au centre pour afficher la barre flottante. L’épingle la garde visible.

- **Écran** permet de choisir un moniteur parmi ceux détectés au démarrage de la session. Le partage commence sur l’écran principal.
- **Affichage** indique la définition reçue, le codec, le débit et la cadence. Par défaut, **Auto · 100 % si possible** affiche un pixel physique par pixel reçu si la place suffit. Sinon, le bureau entier reste visible à échelle réduite. **Adapter à la fenêtre** permet aussi d’agrandir un petit bureau.
- **Affichage → Échelle** conserve autant que possible la zone centrale lors du zoom. Pour lire du texte fin, essayer **100 % · Pixels réels** ou **200 %**. À 200 %, le lecteur double les pixels sur chaque axe sans lissage. À 125 % et 150 %, il conserve le lissage pour éviter des traits irréguliers. Si le lecteur signale une définition réduite, essayer **Qualité vidéo → Définition native** dans le même menu.
- **Affichage → TailVision** permet de comparer le mode standard et le mode économie de données sur les clients Windows compatibles. Voir le [protocole de test](tailremote-2.6.1.md).
- **Son** active ou coupe le son du PC distant après autorisation. Le microphone reste hors partage.
- **Texte** propose deux boutons pour transférer le contenu du presse-papiers sans le coller. Autoriser l’accès au presse-papiers dans le navigateur si nécessaire.

### Copier et coller avec le clavier

Sur Windows, cocher **Presse-papiers (texte)** avant de partager par code ou, pour une connexion par mot de passe, lorsque le poste indique **Prêt**. Seul le texte brut est pris en charge, jusqu’à 16 Kio en UTF-8 par transfert. Aucune synchronisation en arrière-plan.

- **Du PC distant vers la console** — sélectionner du texte dans le bureau distant et appuyer sur **Ctrl+C**. Attendre « Texte copié sur ce poste » puis coller dans une application locale.
- **De la console vers le PC distant** — copier du texte localement, cliquer dans le champ distant et appuyer sur **Ctrl+V**. Le lecteur attend la confirmation de Windows avant de coller. Garder le champ actif jusqu’au collage.

## Fonctionnement et limites

L’onglet reçoit un secret éphémère à la création de la demande. Le contrôleur exige également une session Web valide dans la bonne organisation. L’hôte prouve son identité avec le certificat d’enrôlement. Un clic sur **Partager** génère un nouveau code avec le générateur de TailRemote. Le poste enregistre auprès du contrôleur une empreinte liée à la demande. Le jeton permanent du mode Direct reste indépendant. En mode assisté, la validation du code dans l’onglet demandeur permet l’ouverture du WebSocket du poste. Une connexion du poste et une offre WebRTC au maximum sont acceptées par demande. Le contrôleur vérifie périodiquement la validité de la session et coupe le relais sur révocation ou retrait.

L’hôte utilise la classe Session de TailRemote. La page reprend les modules codec.js, input-sender.js, display-switcher.js et clipboard-data.js de [TailRemote v2.6.1](https://github.com/LewisOrton/tailremote/tree/e2adb37a84fefba76d1cbda851d440095f51fbc1/web) sous [AGPLv3](../cmd/directory/web/LICENSE). Le laboratoire et le lecteur partagent la fonction de sélection de la paire ICE de rtc-stats.js. Le zoom et la barre d’outils conservent les adaptations WeRemote. La console ne propose pas de transfert de fichiers. Le client portable fonctionne sans service. Le [MSI](windows-service.md) inclut le service de déverrouillage. Le navigateur rejoint le relais en TLS sur le port partagé ou par le tunnel SSH en mode privé. Le contrôleur est de confiance pour la signalisation.

Le poste renouvelle sa disponibilité toutes les cinq secondes. Si son contact avec le contrôleur est perdu pendant 20 secondes ou si les paquets WebRTC du navigateur cessent pendant 30 secondes, le partage se termine. Un bureau immobile continue de transmettre les contrôles de connexion. La révocation du poste ou la déconnexion de l’administrateur interrompent aussi une session en cours.

## Vérification

Sur Linux avec Docker Compose, Chromium, Playwright, Python websockets 16, OpenSSL et les dépendances de compilation TailRTC, libérer 28789 sur la boucle locale puis lancer les tests.

```bash
make test
make native
WEREMOTE_CONTROL_TEST=1 WEREMOTE_LONG_TEST=1 python3 tests/directory.py
WEREMOTE_CONTROL_TEST=password python3 tests/directory.py
```

Le test utilise une mire, un certificat jetable et des événements de saisie simulés. La sonde simule les réponses du poste. Le test du presse-papiers utilise le canal WebRTC et le presse-papiers de Chromium. La sonde transmet des trames de silence Opus sur demande pour vérifier la lecture audio. Les tests Windows vérifient séparément les transferts de texte et la réduction du panneau. Sur le poste pilote, vérifier le basculement entre moniteurs, le son réel, la netteté du texte et un aller-retour du presse-papiers avec des accents. Recommencer sans cocher les options et vérifier que **Son** et **Texte** restent désactivés.
