# WeRemote Assistance sur Google Play

![Bannière WeRemote](banniere.png)

**Version 0.9.0, code 15** · Paquet `pro.weaccess.assist` · Android 8.0 minimum (API 26), cible API 36 · Interface Android en français.

[Bundle non signé](../../android/distribution/play.zip) · [Empreintes et révision](../../android/distribution/unsigned.json) · [Compilation et essais](https://github.com/weaccess/weremote/actions/runs/51312011691) · [Parcours d’assistance](../android.md)

Le dossier prépare un **test fermé**. Le titulaire du compte développeur doit valider les déclarations, fournir la clé d’import et déposer le bundle. Aucune soumission automatique. Le signalement Play Protect sur le pilote téléchargé depuis Chrome reste à examiner. Conserver les protections et suivre la [procédure de diagnostic](../android.md#identifier-le-fichier-signalé).

## Fiche proposée

| Champ | Proposition |
|---|---|
| Nom | WeRemote Assistance |
| Catégorie | Outils |
| Support | `weremote@weaccess.fr` à confirmer comme adresse suivie |
| Site | Adresse publique de support WeAccess à confirmer avant publication |
| Confidentialité | Publier la [notice](../../cmd/directory/web/privacy.html) sur une URL publique durable et vérifier le lien intégré dans l’application |
| Icône | [PNG 512 × 512](icone.png) |
| Image de présentation | [PNG 1024 × 500](banniere.png) |
| Captures téléphone | [Demander de l’aide](assistance.png) et [Vos choix de partage](confidentialite.png), 1080 × 1920, émulateur Android 15 |

### Français

**Description courte**

Partagez votre écran avec votre technicien et arrêtez la session à tout moment.

**Description complète**

Pour recevoir une assistance sur votre téléphone ou votre tablette Android, contactez votre support. Scannez le QR code d’inscription ou ouvrez « Saisie manuelle » pour entrer le code WR ou les neuf chiffres de votre technicien. Vérifiez son adresse e-mail et son organisation avant d’autoriser le partage.

En lecture seule, le technicien peut vous indiquer une zone et vous effectuez les gestes. Sur les appareils compatibles, vous pouvez aussi autoriser des appuis et des glissements dans l’application choisie pour la durée de la session. Cette option utilise le service d’accessibilité et reste facultative.

Une notification permet d’arrêter le partage à tout moment. Une session dure au maximum 20 minutes. Si votre équipe utilise WeRemote, vous pouvez aussi inscrire votre téléphone par code ou QR code pour recevoir les prochaines demandes. Chaque intervention exige votre accord.

Communiquez votre code uniquement au support que vous avez contacté. Fermez les applications sensibles et masquez les notifications personnelles avant de partager l’écran.

### English

**Short description**

Share your screen with a technician and stop the session at any time.

**Full description**

WeRemote Assistance helps you get support for an Android phone or tablet. The Android app is currently in French. Scan the registration QR code or choose “Saisie manuelle” to enter the WR code or the nine digits from your technician. Verify their email address and organization before sharing your screen.

In view-only mode the technician can point out an area and you perform the actions. On compatible devices you can also allow taps and swipes in one app you select for this session. This optional feature uses Android’s accessibility service.

Stop sharing from the notification at any time. Each session lasts up to 20 minutes. If your team uses WeRemote, you can optionally register your phone with a code or QR code to receive future requests. You approve each session.

Share your code only with support you contacted. Close sensitive apps and hide private notifications before sharing.

## Préparer le bundle sur le poste de signature

1. Vérifier le nom légal de l’éditeur, les contacts de support et de confidentialité et la disponibilité publique des deux URL hors réseau autorisé. Faire valider les durées de conservation, les sous-traitants, les lieux de traitement et les modalités d’exercice des droits. Le domaine de la console est réservé aux réseaux autorisés. Héberger la notice séparément et adapter le lien de confidentialité intégré avant une publication publique. Ne pas élargir la liste des réseaux autorisés.
2. Choisir la clé de signature d’application **avant la première diffusion**. Pour permettre les mises à jour entre Google Play et l’APK direct, utiliser la même identité d’application dans [Play App Signing](https://developer.android.com/studio/publish/app-signing) et pour l’APK de diffusion. Conserver une clé d’import distincte. Le pilote `.pilot` possède une identité séparée.
3. Depuis la racine d’une copie vérifiée du dépôt, contrôler les deux empreintes et le contenu du bundle. Les commandes ci-dessous utilisent un JDK 17 et la clé d’import personnelle de l’éditeur. Adapter le chemin et l’alias. Laisser les outils demander les mots de passe dans le terminal.

```sh
set -eu
mkdir -p .android-release
python3 - <<'PY'
from pathlib import Path
import hashlib, json, zipfile
base = Path("android/distribution")
meta = json.loads((base / "unsigned.json").read_text())
archive = base / "play.zip"
if "sha256:" + hashlib.sha256(archive.read_bytes()).hexdigest() != meta["play"]:
    raise SystemExit("Empreinte de l’archive incorrecte")
with zipfile.ZipFile(archive) as z:
    data = z.read("app-release.aab")
if hashlib.sha256(data).hexdigest() != meta["bundleSha256"]:
    raise SystemExit("Empreinte du bundle incorrecte")
Path(".android-release/unsigned.aab").write_bytes(data)
PY
jarsigner -keystore "$HOME/.weremote-signing/play-upload.p12" -storetype PKCS12 \
  -signedjar .android-release/WeRemote-play.aab .android-release/unsigned.aab play-upload
jarsigner -verify -verbose -certs .android-release/WeRemote-play.aab
keytool -printcert -jarfile .android-release/WeRemote-play.aab
```

Comparer le certificat avec la clé d’import enregistrée dans Play Console. Déposer uniquement le fichier signé `.android-release/WeRemote-play.aab`. Conserver les clés privées et les mots de passe hors du dépôt, du VPS et des échanges avec le support.

## Déclarations à vérifier avec l’éditeur

| Rubrique | Comportement de la version préparée |
|---|---|
| Accès à l’application | Le client saisit le code communiqué par le technicien authentifié. Pour les vérificateurs, prévoir une démonstration isolée sans données réelles, un technicien de test et un accès limité à l’environnement de démonstration. Ne transmettre aucun secret de production. |
| Partage d’écran | `mediaProjection` après validation locale, notification et action d’arrêt visible. La vidéo peut contenir des données personnelles et des notifications. Le contrôleur relaie le flux chiffré sans enregistrer l’écran. |
| Accessibilité | `isAccessibilityTool=false`. L’utilisateur choisit une application et active cette option. Le service vérifie localement l’application active et transmet uniquement les gestes directs autorisés pendant cette session. Pas de lecture du contenu des fenêtres par ce service. La lecture seule reste disponible. |
| Disponibilité | Service de premier plan `specialUse` pour les demandes en arrière-plan sur téléphone inscrit, après activation volontaire et avec notification de retrait. Décrire le besoin et vérifier l’admissibilité avant dépôt. |
| Batterie | Conseil facultatif après activation de la réception. Le bundle Play ouvre la fiche de WeRemote via `ACTION_APPLICATION_DETAILS_SETTINGS`. Compiler avec `:app:bundleRelease` sans le paramètre `consoleApk`. La CI et l’import refusent un bundle qui déclare `REQUEST_IGNORE_BATTERY_OPTIMIZATIONS`. Vérifier les [conditions Google Play](https://developer.android.com/training/monitoring-device-state/doze-standby#exemption-cases) avant toute modification. |
| Redémarrage | `RECEIVE_BOOT_COMPLETED` permet de reprendre la réception après le premier déverrouillage si le client a coché l’option. Montrer la notification et sa désactivation dans la vidéo de démonstration. La capture et les gestes nécessitent toujours un nouvel accord. |
| Notifications Firebase | Facultatives et réservées au cloud. Documenter les identifiants d’installation, jetons de livraison et métadonnées de connexion du SDK dans la déclaration de sécurité des données. Tester le consentement, le retrait et la voie HTTPS sans Google. |
| Caméra | Lecture locale des QR codes, permission demandée au lancement du scanner. La saisie manuelle reste disponible. |
| Sécurité des données | Examiner séparément le flux écran et gestes, les identifiants de session et d’appareil, le modèle, la clé publique, les adresses IP, les comptes opérateurs et les journaux. Décrire les destinataires, le caractère nécessaire ou facultatif et le traitement éphémère au regard des définitions Play. |
| Conservation | Événements de sécurité en base pendant 30 jours. Les fiches inscrites persistent après révocation jusqu’à suppression. Documenter la rétention des journaux techniques et des sauvegardes. |

## Avant d’ouvrir le test

- Vérifier les [règles d’utilisation de l’API AccessibilityService](https://support.google.com/googleplay/android-developer/answer/10964491?hl=fr), les [services de premier plan](https://support.google.com/googleplay/android-developer/answer/13392821?hl=fr) et le [formulaire de sécurité des données](https://support.google.com/googleplay/android-developer/answer/10787469?hl=fr). Compléter la classification du contenu, l’audience et les informations relatives aux annonces. Faire confirmer les réponses par l’éditeur.
- Enregistrer sur téléphone un parcours vidéo pour les déclarations. Montrer la demande d’aide, le refus, la lecture seule, la divulgation des gestes optionnels et le consentement, la suspension hors application, l’arrêt, puis l’activation et le retrait de la disponibilité. Utiliser uniquement des données de démonstration.
- Vérifier les licences des dépendances et la provenance des binaires. Tester le téléchargement Play, l’installation et la mise à jour sur plusieurs appareils réels. Vérifier que la fiche et les clés survivent à deux versions de diffusion successives.
- Pour le test fermé, inscrire les testeurs dans Play Console et leur transmettre le lien de participation. La publication sur Google Play reste soumise à l’examen de Google.
