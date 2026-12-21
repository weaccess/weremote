# Pilote de prise en main depuis l’annuaire

Ce POC permet à une personne devant un PC Windows x64 inscrit d’autoriser le partage de l’écran principal, du clavier et de la souris. Une seule session à la fois sur le contrôleur, toutes organisations confondues, pour 60 secondes maximum après accord. Utiliser un poste de test, une session Windows interactive non élevée et un opérateur identifié de vive voix. Chaque organisation a encore une clé d’administration partagée.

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
3. Dans Chrome ou Edge sur le poste administrateur, actualiser [l’annuaire](http://127.0.0.1:28788/) avec Ctrl+F5, vérifier l’organisation et le poste puis choisir **Connecter**. Communiquer les six chiffres à la personne devant le PC. **Test d’accord** et **Test vidéo local** restent indépendants et ne démarrent aucune prise en main.
4. Sur Windows, lire la demande de prise en main, vérifier l’identité du demandeur et saisir le code avant de cliquer sur **Partager**. Ne jamais autoriser une demande inattendue. Laisser la fenêtre d’autorisation visible.
5. Le lecteur apparaît dans le même onglet. Cliquer dans l’image et saisir quelques lettres dans le Bloc-notes préalablement ouvert. Échap libère le clavier. Tester **Retirer** côté poste puis, avec une nouvelle demande, **Arrêter la session** côté navigateur. Vérifier l’arrêt du flux.
6. Si seul le test d’accord apparaît, vérifier la version Windows et la disponibilité. Si le partage est accepté sans image, vérifier le tunnel 28789, la disponibilité de l’écran et les codecs. Une coupure, une nouvelle page ou une session expirée nécessitent une nouvelle demande.

## Fonctionnement et limites

L’onglet reçoit un secret éphémère à la création de la demande. Le contrôleur exige également la clé de la bonne organisation. L’hôte prouve son identité avec le certificat d’enrôlement. Seul un clic local sur **Partager** dans une demande de contrôle ouvre le WebSocket authentifié. Une connexion du poste et une offre WebRTC au maximum sont acceptées par demande. Le contrôleur vérifie périodiquement la validité de la session et coupe le relais sur révocation ou retrait.

L’hôte utilise directement la classe Session de TailRemote, en 1080p maximum à 30 images/s et 4 Mbit/s, avec préférence H.265 et repli H.264 lors de la négociation. La page embarque les modules codec.js et input-sender.js de [TailRemote v2.3.2](https://github.com/LewisOrton/tailremote/tree/38c2dde9fd7676e7f7ddf83206569d984089899f/web) sous [AGPLv3](../cmd/directory/web/LICENSE). Elle propose un lecteur simplifié. Le POC ne propose ni transfert de fichiers, ni presse-papiers, ni audio, ni accès sans surveillance. Il n’installe pas de service. Le trafic passe par le relais et le tunnel SSH. Le contrôleur est de confiance pour la signalisation.

## Vérification

Sur Linux avec Docker Compose, Chromium, Playwright, Python websockets 16, OpenSSL et les dépendances de compilation TailRTC, libérer 28789 sur la boucle locale puis lancer les tests.

```bash
make test
make native
WEREMOTE_CONTROL_TEST=1 python3 tests/directory.py
```

Le test utilise une mire, un certificat jetable et des événements de saisie simulés. Il ne valide pas les pilotes graphiques ni les actions dans la session Windows du PC cible.
