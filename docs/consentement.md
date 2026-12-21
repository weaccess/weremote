# Étape 4C.1 — Inscription graphique et accord temporaire

Ce pilote permet à l’administrateur d’une organisation de demander un accord à une personne devant un poste inscrit. L’accord porte sur un **test de consentement**. Il ne lance aucune capture, ne donne aucun accès au clavier ou à la souris et n’émet aucun jeton de prise en main.

## Mettre à jour un pilote 4B

Sur le VPS, conserver `.env.directory` et les volumes. La migration PostgreSQL ajoute les champs de disponibilité et de demande au démarrage. La mise à jour redémarre le contrôleur. Elle conserve les organisations, leurs clés et les identités des postes.

```bash
cd /srv/weremote
git pull --ff-only
./directory.sh start
./directory.sh status
```

Pour une première installation, commencer par le [déploiement de l’annuaire](annuaire.md). Utiliser le tunnel SSH existant et actualiser la [console](http://127.0.0.1:28788/) avec Ctrl+F5. Si nécessaire, rouvrir le tunnel depuis le poste administrateur.

```powershell
ssh -N -o ExitOnForwardFailure=yes -p 32133 -L 28788:127.0.0.1:28788 codex@adresse-du-vps
```

Sur Windows, arrêter l’ancienne commande `weremote online` avec Ctrl+C. Télécharger l’artefact **tailremote-weremote-windows-x64-unsigned** d’une [compilation réussie](https://github.com/weaccess/weremote/actions/workflows/tailremote-windows.yml). Extraire le paquet portable conformément au [guide Windows](annuaire.md#inscrire-win10-test) dans un nouveau dossier. Fermer l’ancienne instance du panneau TailRemote pour éviter de rouvrir l’édition officielle.

## Ouvrir la fenêtre WeRemote

Dans le panneau de la version adaptée, cliquer sur **WeRemote** à droite du titre de partage du poste. Pour ouvrir directement cette fenêtre sans lancer le reste de l’hôte, exécuter depuis le répertoire du nouveau binaire.

```powershell
.\TailRemote.exe --weremote
```

- **Profil déjà inscrit** — Le serveur enregistré est affiché et verrouillé. Utiliser le même compte Windows qu’à l’inscription. Si la fenêtre affiche les champs d’inscription de façon inattendue, vérifier le profil Windows et la version du client avant toute autre action.
- **Nouveau profil** — Dans la console d’administration de la bonne organisation, cliquer sur **Ajouter un poste**. Dans la fenêtre Windows, vérifier ou modifier le serveur HTTPS, par exemple `annuaire.weaccess.pro` ou `serveur.exemple.fr:9443`. Ne pas saisir le préfixe `https://`. Coller le code d’inscription de 64 caractères dans le champ masqué puis cliquer sur **Inscrire ce poste**. Le code est à usage unique et valable dix minutes.

Cliquer ensuite sur **Me rendre disponible** et laisser la fenêtre ouverte. L’organisation est renvoyée par le contrôleur après vérification du certificat. Vérifier son nom. La commande historique `weremote online` signale uniquement la présence. La confirmation locale nécessite la fenêtre graphique.

## Tester la demande

1. Dans l’annuaire, vérifier l’organisation, le nom et l’identifiant du poste. Cliquer sur **Demander un accord**. Un code de six chiffres apparaît pendant 60 secondes au maximum. Le code est communiqué uniquement lors de la création de la demande. Si la page est rechargée, annuler puis recommencer.
2. Communiquer ces chiffres à la personne devant le poste via un canal de confiance. La personne vérifie l’identité de l’administrateur. Une seule clé d’administration par organisation est prise en charge à ce stade. Le logiciel n’atteste pas l’identité nominative de l’opérateur.
3. Sur Windows, choisir **Refuser** ou saisir les six chiffres et cliquer sur **Autoriser**. Un code erroné clôture la demande. La validation est limitée à une tentative par demande.
4. Si l’accord est donné, vérifier **Accord temporaire donné** dans la console. L’accord expire au bout de 60 secondes. **Retirer** sur le poste, **Annuler** dans l’annuaire ou la fermeture normale de la fenêtre permettent d’y mettre fin plus tôt. **Révoquer** supprime durablement l’autorisation du certificat du poste. Utiliser cette dernière action uniquement pour désinscrire le poste.
5. Contrôler que l’autre organisation ne voit ni le poste ni ses demandes. Une rotation de la clé administrateur annule les demandes et accords de l’organisation concernée.

La fenêtre interroge le contrôleur en HTTPS toutes les cinq secondes. Quand les échanges cessent, le délai de disponibilité expire après 20 secondes. Une reconnexion après ce délai ne réactive pas un accord précédent. Le statut général « en ligne » peut rester visible pendant 45 secondes après une interruption brutale. La fermeture normale envoie immédiatement la fin de disponibilité. Cette version mémorise uniquement la dernière décision par poste.

## Vérification automatisée

Le test Windows exerce la fenêtre native avec un serveur TLS local temporaire sur une machine GitHub Actions éphémère. Le test `python3 tests/directory.py` exerce le contrôleur PostgreSQL et la console avec deux organisations et des clients HTTPS de test. Vérifier aussi la chaîne complète sur le Windows 10 pilote avant le passage à la vidéo.
