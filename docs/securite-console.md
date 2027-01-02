# Revue de sécurité de la console WeRemote

**Accès limité aux opérateurs autorisés.** La configuration privée reste le choix par défaut. Le [pilote HTTPS sur une IP](port-partage.md) permet un essai sans tunnel depuis des réseaux connus. Le [mode public](exploitation.md) nécessite une activation explicite. La validation sur Internet et les tests de charge restent à réaliser.

## Périmètre et preuves

Revue du contrôleur Go, des routes Web, de PostgreSQL, du flux d’inscription, des cookies, des rôles et de la configuration Compose du dépôt. Tests exécutés sur deux organisations de test avec Docker Compose, Chromium, un authentificateur WebAuthn virtuel et un serveur SMTP local isolé. Aucun envoi vers une boîte réelle. Les tests de vidéo utilisent le moteur natif avec un poste de test synthétique.

| Contrôle | Constat et résultat |
|---|---|
| Comptes | Une adresse normalisée et vérifiée identifie une organisation. Aucun rattachement par simple nom ou domaine e-mail. Mandat du propriétaire vérifié côté serveur. Les migrations préservent les certificats. |
| Identité des intervenants | L’adresse affichée sur Windows et Android provient du compte vérifié associé à la session. Elle identifie un compte. Réserver un compte à chaque technicien et refuser les demandes imprévues. |
| Invitations | Lien aléatoire de 32 octets dans le fragment de l’URL, retiré de l’historique à l’ouverture. Seule son empreinte est enregistrée. Les liens pour rejoindre une équipe restent valables jusqu’à leur utilisation, leur remplacement ou leur révocation. Les liens de création d’organisation expirent après 30 minutes. Consommation atomique lors de l’activation. Retrait vérifié même après l’étape QR. |
| Authentification | Mot de passe bcrypt coût 12, TOTP chiffré par AES-GCM ou code e-mail à six chiffres, défi de cinq minutes à usage unique. Rejeu du code TOTP refusé. Passkey avec vérification de l’utilisateur. Le serveur refuse le démarrage si la clé de chiffrement ne déchiffre pas l’échantillon TOTP contrôlé. |
| Secours par e-mail pour les comptes TOTP | Activation individuelle après mot de passe et application depuis moins de cinq minutes. Envoi à la seule adresse vérifiée, une tentative, session sans confiance du navigateur ni droits liés à une authentification récente. Désactivation lors de la réinitialisation du mot de passe. |
| Récupération | Lien aléatoire de 32 octets dans le fragment, distinct de l’activation, valable 15 minutes. Consommation atomique et révocation des sessions et des navigateurs de confiance. Dix codes à usage unique de 128 bits, liés au compte et stockés sous forme d’empreintes. |
| Journal | Historique en base sur 30 jours, limité à l’organisation du propriétaire ou au membre connecté. Les événements sans identifiant de compte restent dans les logs techniques. Une erreur de journalisation est signalée sans annuler une opération validée. |
| Sessions | Cookie hôte seul, Secure, HttpOnly et SameSite Strict. Quatre heures maximum. La gestion des utilisateurs, des clés d’accès, des licences et des règles réseau exige une authentification récente par mot de passe et code. Confiance de sept jours désactivée par défaut, révocable. |
| [Accès réseau par organisation](comptes.md#accès-réseau-par-organisation) | Filtrage sur l’adresse TCP des sessions connectées. Modification réservée aux administrateurs et propriétaires après authentification récente. La mise à jour, la révocation des sessions et navigateurs de confiance et l’événement de sécurité sont validés dans la même transaction. La liste globale du VPS reste applicable. |
| Autorisations | Tests d’isolation inter-organisations et de restriction d’un technicien à un site et un groupe. Les changements de droits déconnectent le membre. La session émettrice est vérifiée à l’ouverture et pendant le relais. La déconnexion interrompt la vidéo. |
| Interface | Origine et hôte configurés explicitement. Les écritures exigent Origin et un en-tête applicatif. CSP, protection contre l’intégration en iframe, interdiction du cache, HSTS sur l’origine HTTPS. Le script Turnstile est limité à la page d’inscription configurée et à une page de vérification distincte du formulaire de connexion. |
| Messagerie | Connexion SMTP sous TLS 1.2 minimum avec vérification du nom du relais. STARTTLS avec authentification testé en local. Pas de repli en clair. Les liens sont construits depuis DIRECTORY_ORIGIN. Réponse publique générique et traitement asynchrone. |
| Anti-abus | [Filtrage local des domaines jetables](../cmd/directory/disposable/README.md) à la création des comptes. Par adresse et type de lien, au plus trois envois par heure et au moins une minute entre envois, compteurs en base. Vérifications de mot de passe limitées à 5 par identifiant et 30 par IP par minute en mémoire. La base limite chaque couple IP et identifiant à 15 vérifications sur 15 minutes, redémarrages compris. Ces quotas incluent les vérifications réussies. La configuration refuse les inscriptions publiques libres sans clés Turnstile. |
| Conteneurs | En mode privé, console et TURN/TCP sur la boucle locale. En mode partagé restreint, filtrage IP de la console et du relais à la négociation TLS. PostgreSQL sur réseau interne sans port publié. Contrôleur sans capacités Linux, utilisateur 10001, racine en lecture seule. La variable SMTP reste lisible par les opérateurs Docker. |
| Port partagé | Essai local sous Chromium avec certificats PEM de test et trois noms sur TCP 443. Refus de la console et du relais depuis une IP non autorisée, présence de l’agent préservée. Vérification du nom TLS et de l’hôte HTTP, de la présence via l’ancien nom, de la vidéo TailRTC, du presse-papiers et des commandes via TURN/TLS. |
| Mode public | Quotas TLS, HTTP, récupération et WebSocket par IP ou /64 IPv6, délais progressifs et limitation du débit TURN/TLS. Les listes IP des organisations et les autorisations des agents restent en vigueur. Les routes de migration sont fermées. |
| Invitations et formule gratuite | Invitation nominative par un propriétaire désigné pour créer un parc indépendant. Le contrôleur limite chaque organisation gratuite à un propriétaire, 10 appareils et une intervention simultanée. Les inscriptions Windows et Android concurrentes sont sérialisées par organisation. Les membres d’une équipe requièrent une licence valide. |
| Exploitation | Audit privé, métriques agrégées sur la boucle locale du conteneur, alertes et sauvegarde chiffrée avec test de restauration et contrôle des secrets TOTP. Les tâches planifiées nécessitent une installation explicite. |
| [Assistance Android](android.md) | Invitation unique liée à la session d’administration, organisation vérifiée sur le téléphone, certificat Android Keystore pour la fiche et accord local avant chaque partage. Deux accès sans certificat client sont distincts. Le lien de téléchargement de l’APK expire sous cinq minutes et le code d’assistance ponctuelle est à usage unique. Signature de diffusion et validation sur appareils physiques requises avant déploiement client. |
| Notifications | Activation d’un compte secondaire et avis au propriétaire de son organisation vérifiés dans la boîte de test. |
| Dépendances (revue initiale) | Tests Go avec détecteur de courses, go vet et go mod verify réussis. govulncheck v1.11.0 ne signale aucune vulnérabilité connue dans les chemins analysés du contrôleur et le binaire Linux extrait du conteneur de test (Go 1.26.12). |
| Service Windows pilote | [Vérification de l’installation et du retrait](https://github.com/weaccess/weremote/actions/runs/51153059423). L’accès à l’écran verrouillé exige une activation locale avec élévation, la clé de service associée à la fiche, une session valide d’un [membre autorisé sur le poste](comptes.md) et le mot de passe du poste. La console ne redemande pas le second facteur. Le contrôleur vérifie les droits pendant l’intervention et à la reprise du bureau, qui reste limitée au même opérateur, à la même session et au même panneau. L’écran sécurisé et les transitions de bureau nécessitent encore un essai physique. |
| Client distribué | SHA-256 des fichiers EXE et MSI égaux au manifeste de la version 2.4.0. Contrôle de la révision WeRemote lors de l’import et de l’architecture x64 lors des tests. La table de signature du fichier PE est vide. Le manifeste et le fichier sont servis par la même origine. |

Les réponses de validation Turnstile ont été simulées pour contrôler le traitement du nom, de l’action, du statut HTTP et des erreurs. Le test après redémarrage vérifie le plafond persistant et la conservation des événements.

Cette revue ne vérifie ni le système du VPS, ni son pare-feu, ni Traefik, ni les certificats publics, ni le fournisseur SMTP, ni le service Turnstile réel. La vérification des modules Go ne couvre pas le code natif Windows, le noyau, les paquets du système et toutes les images. Il ne s’agit pas d’une certification indépendante.

## Points à traiter avant ouverture

| Priorité | Sujet | Condition de passage |
|---|---|---|
| Avant généralisation du relais | Le pilote TURN/TLS isole les sessions et applique les [plafonds configurés](licences.md). | Valider le débit configuré et la charge sur plusieurs réseaux réels, y compris des réseaux filtrés. Ne jamais publier le port TURN en clair. |
| Avant tout élargissement de la console | Le mode partagé exige une adresse source réelle. Le mode restreint exige aussi une liste de réseaux autorisés. | Vérifier les certificats publics, leur renouvellement et le refus depuis une autre IP sur le VPS. Ne pas faire confiance à une adresse de proxy partagée. Ne jamais exposer directement 28788. |
| Élevée | La perte de tous les facteurs du propriétaire peut bloquer le parc. Le code par e-mail dépend du contrôle de la boîte. | Protéger les comptes privilégiés par application ou passkey, sécuriser la boîte et les sauvegardes. Conserver les codes de secours hors de la messagerie, définir la procédure en cas de perte de tous les facteurs et tester une restauration complète des données et de la clé avant généralisation. |
| Élevée | Un proxy peut masquer l’adresse source. Une saturation ou un redémarrage affecte les compteurs en mémoire. Les utilisateurs partagent un relais et les ressources du même contrôleur. | Limiter par IP réelle au frontal, adapter les plafonds par organisation, contrôler la charge, superviser les échecs et les coûts SMTP. Vérifier Turnstile avant inscription libre. |
| Élevée pour la diffusion du client | Exécutable Windows non signé. | Signer et horodater le client avec Authenticode, vérifier la provenance des builds et publier une preuve d’intégrité indépendante avant diffusion large. |
| À renforcer | Journal applicatif local modifiable par un opérateur de la base. L’historique des sessions conserve des données personnelles. | Protéger les journaux, fixer la rétention, tester les alertes et tracer les changements de rôles et les accès sensibles dans un stockage indépendant. Tester la séparation des accès avec un tiers. |

## Prochaines protections recommandées

Ces mesures restent à mettre en œuvre ou à valider en exploitation. Les classer selon les conséquences pour les clients et la disponibilité du service.

1. **Empêcher une prise de contrôle frauduleuse.** Exiger une passkey avec vérification de l’utilisateur pour les administrateurs et l’accès permanent. Demander une nouvelle preuve juste avant un changement de règles réseau ou de droits. Avertir le propriétaire sur un canal vérifié en cas de modification et conserver l’ancienne et la nouvelle règle dans un journal externe à accès limité. Prévoir une procédure de récupération à deux personnes si tous les réseaux autorisés sont perdus.
2. **Protéger la distribution.** Signer et horodater l’EXE et le MSI. Conserver une identité de signature Android durable. Exiger une signature de publication vérifiée par le client pour les mises à jour et tester le rejet d’un fichier altéré et d’une version obsolète.
3. **Limiter les abus de ressources.** Utiliser les [plafonds de sessions](licences.md) par serveur, organisation et compte. Surveiller la charge et la bande passante du relais.
4. **Détecter et récupérer.** Centraliser les événements hors du VPS avec rétention limitée. Superviser les échecs de connexion, la disponibilité du relais et de la base, le renouvellement des certificats et l’espace disque. Sauvegarder la base chiffrée hors site et protéger la clé de chiffrement des facteurs séparément. Tester une restauration isolée, chronométrer le retour en service et vérifier les comptes, les restrictions réseau et les révocations avant toute remise en ligne.

## Préparation d’un pilote HTTPS restreint

Suivre la [procédure de bascule et de retour arrière](port-partage.md). Vérifier que la sauvegarde de la base et de la clé permet de rétablir les comptes TOTP. Conserver les inscriptions sur invitation.

Pour une phase ultérieure, enregistrer `remote.weaccess.pro` chez Cloudflare Turnstile, configurer `DIRECTORY_TURNSTILE_SITE_KEY` et `DIRECTORY_TURNSTILE_SECRET` puis définir `DIRECTORY_SIGNUP=open`. Le serveur valide l’action `signup` et le nom d’hôte. Vérifier le refus d’une preuve absente et le succès d’une preuve réelle. Cette option ne modifie pas le filtrage IP.

## Reproduire les contrôles dans un environnement isolé

```sh
make test
make native
go mod verify
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./cmd/directory ./cmd/weremote-license
WEREMOTE_CONTROL_TEST=1 python3 tests/directory.py
WEREMOTE_CONTROL_TEST=password python3 tests/directory.py
WEREMOTE_SHARED_TEST=1 WEREMOTE_CONTROL_TEST=lock python3 tests/directory.py
DIRECTORY_TURN_PORT=0 WEREMOTE_SHARED_TEST=1 WEREMOTE_CONTROL_TEST=1 python3 tests/directory.py
WEREMOTE_SHARED_TEST=26443 WEREMOTE_PUBLIC_TEST=1 WEREMOTE_CONTROL_TEST=lock python3 tests/directory.py
python3 tests/ops_alerts.py
python3 tests/operations.py
```

Le scénario public utilise un port local libre, des boîtes locales et un widget Turnstile simulé dans Chromium. Il teste le passage du filtrage global au mode public, la protection de la connexion, la fermeture des inscriptions libres et la création d’une organisation invitée. Les tests de sauvegarde exigent age et age-keygen. Le port TURN privé attendu du navigateur est 28789. Choisir un port différent uniquement pour les essais HTTPS avec relais partagé.

Le scénario `lock` utilise deux certificats et deux flux vidéo TailRTC successifs sous Chromium. Il vérifie la reprise en plein écran, la saisie et l’unicité de l’historique après redémarrage du contrôleur. Les changements de session Windows sont simulés par les messages du panneau et du service. Compléter ce test par l’[essai physique](windows-service.md#essai-sur-win10-test).

Les tests Compose créent leur propre projet et leur propre volume. Ils requièrent Go, Docker Compose, OpenSSL, Python, websockets 16, cryptography, Chromium, Playwright et les [prérequis du moteur natif](laboratoires.md#démarrer-sans-docker). Le test du port partagé utilise aussi Pillow, zxing-cpp et `certutil` (paquet Debian `libnss3-tools`) dans un profil temporaire. Utiliser `WEREMOTE_SHARED_TEST=443` pour imposer le port 443 de la boucle locale si celui-ci est libre et accessible à Docker. Les données des boîtes locales temporaires sont supprimées à la fin du test. N’utiliser aucune adresse réelle dans ces tests.
