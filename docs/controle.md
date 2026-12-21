# Pilote de prise en main depuis l’annuaire

Ce POC permet à une personne devant un PC Windows x64 inscrit d’autoriser le partage de ses écrans, du clavier et de la souris. Une seule session à la fois sur le contrôleur, toutes organisations confondues, pour 60 secondes maximum après validation du code. Utiliser un poste de test, une session Windows interactive non élevée et un opérateur identifié de vive voix. Chaque organisation a encore une clé d’administration partagée.

## Mettre à jour le contrôleur existant

Conserver la configuration et les volumes. Sur le VPS, lancer les commandes suivantes.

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

Si le tunnel 28788 est déjà actif, ajouter uniquement la redirection 28789 dans une seconde connexion. Le navigateur doit toujours joindre TURN sur 127.0.0.1:28789. Le serveur TURN ne démarre qu’après autorisation du poste.

## Poste Windows

1. Quitter WeRemote via son icône de notification et fermer la version précédente. Extraire le nouveau ZIP portable dans un répertoire distinct selon le [guide Windows](annuaire.md#inscrire-win10-test).
2. Depuis le même profil Windows, ouvrir **WeRemote** dans le panneau ou exécuter `.\TailRemote.exe --weremote`. Conserver l’identité existante. Cliquer sur **Me rendre disponible**. Les deux fenêtres peuvent ensuite être fermées. Un nouveau poste doit d’abord [s’inscrire](consentement.md).
3. Dans Chrome ou Edge, actualiser [l’annuaire](http://127.0.0.1:28788/) avec Ctrl+F5. Vérifier l’organisation et le poste, choisir **Qualité vidéo** puis **Connecter**. Si seul **Test d’accord** apparaît, vérifier la disponibilité et la mise à jour des deux côtés.
4. Sur Windows, vérifier qui demande la prise en main. **Partager** donne accès à tous les écrans, au clavier et à la souris. Si besoin, cocher séparément **Partager le son du PC** et **Partager le presse-papiers (texte)** avant de cliquer. Les deux options sont désactivées par défaut. Refuser toute demande inattendue.
5. Lire à l’administrateur les six caractères affichés sur Windows, par exemple `ABC-123`. Garder cette fenêtre visible. Dans l’onglet à l’origine de la demande, saisir le code dans les 60 secondes et cliquer sur **Valider et ouvrir**. Une tentative incorrecte annule la demande.
6. Cliquer dans l’image pour prendre la main et tester la saisie dans le Bloc-notes. Échap libère le clavier. Tester **Retirer** côté poste puis, avec une nouvelle demande, **Arrêter** côté navigateur. Vérifier l’arrêt du flux. Une coupure, un rechargement de page ou une session expirée nécessitent une nouvelle demande.

Les codes d’inscription et du **Test d’accord** continuent de partir de la console. **Test d’accord** et **Test vidéo local** ne démarrent aucune prise en main.

## Qualité et commandes du lecteur

Le choix **Qualité vidéo** s’applique à la prochaine connexion. Commencer par **Automatique**. Pour comparer la netteté du texte au mode direct, essayer **Définition native**, puis **Échelle → 100 % · Pixels réels** dans le lecteur.

| Profil | Définition demandée | Débit vidéo maximal |
| --- | --- | --- |
| Automatique | Adaptée à l’écran de l’administrateur en pixels physiques | 50 Mbit/s |
| Définition native | Taille de l’écran distant dans les limites du codec | 50 Mbit/s |
| Économique | Jusqu’à 1920 × 1080 | 4 Mbit/s |

TailRemote ajuste le débit avec une cible de 30 images/s. Le lecteur privilégie H.265 avec repli H.264. La définition réelle dépend de la source et des capacités de décodage. Si l’image saccade, essayer **Économique**. En l’absence d’image, vérifier le tunnel 28789 et la disponibilité de l’écran Windows.

En plein écran, remonter la souris en haut au centre pour afficher la barre flottante. L’épingle la garde visible.

- **Écran** permet de choisir un moniteur parmi ceux détectés au démarrage de la session. Le partage commence sur l’écran principal.
- **Échelle** affiche la définition reçue, le codec, le débit et la cadence. Choisir l’ajustement à la fenêtre, les pixels réels ou un zoom de 125 à 200 %. Agrandir l’image ne recrée pas les détails absents du flux.
- **Son** active ou coupe le son du PC distant après autorisation. Le microphone reste hors partage.
- **Texte** transfère le presse-papiers à la demande. Copier sur le poste de départ, sélectionner le sens du transfert, puis coller avec Ctrl+V à destination. Autoriser l’accès au presse-papiers dans le navigateur si nécessaire. Limite de 16 Kio en UTF-8 par transfert. Le lecteur ne synchronise rien en arrière-plan.

## Fonctionnement et limites

L’onglet reçoit un secret éphémère à la création de la demande. Le contrôleur exige également la clé de la bonne organisation. L’hôte prouve son identité avec le certificat d’enrôlement. Un clic sur **Partager** génère un nouveau code avec le générateur de TailRemote. Le poste enregistre auprès du contrôleur une empreinte liée à la demande. Le jeton permanent du mode Direct reste indépendant. Seule la validation du code dans l’onglet demandeur permet l’ouverture du WebSocket du poste. Une connexion du poste et une offre WebRTC au maximum sont acceptées par demande. Le contrôleur vérifie périodiquement la validité de la session et coupe le relais sur révocation ou retrait.

L’hôte utilise la classe Session de TailRemote. La page reprend les modules codec.js, input-sender.js, display-switcher.js, clipboard-data.js et adapte zoom.js et la barre d’outils de [TailRemote v2.3.2](https://github.com/LewisOrton/tailremote/tree/38c2dde9fd7676e7f7ddf83206569d984089899f/web) sous [AGPLv3](../cmd/directory/web/LICENSE). Le POC ne propose ni transfert de fichiers ni accès sans surveillance. Il n’installe pas de service. Le trafic passe par le relais et le tunnel SSH. Le contrôleur est de confiance pour la signalisation.

## Vérification

Sur Linux avec Docker Compose, Chromium, Playwright, Python websockets 16, OpenSSL et les dépendances de compilation TailRTC, libérer 28789 sur la boucle locale puis lancer les tests.

```bash
make test
make native
WEREMOTE_CONTROL_TEST=1 python3 tests/directory.py
```

Le test utilise une mire, un certificat jetable et des événements de saisie simulés. Les commandes de changement d’écran, de son et de transfert de texte utilisent des réponses simulées. Sur le poste pilote, vérifier le basculement entre moniteurs, le son réel, la netteté du texte et un aller-retour du presse-papiers avec des accents. Recommencer sans cocher les options et vérifier que **Son** et **Texte** restent désactivés.
