# WeRemote sur Android

**Recommandation pour le pilote** — Commencer par une application Web installable (PWA) pour piloter un PC Windows depuis Android. Tester séparément le partage d’écran d’un téléphone avec accord local. Ces deux rôles demandent des développements différents.

| Besoin | Faisabilité | Première livraison proposée |
|---|---|---|
| Android pilote Windows | Bonne | Console installable depuis Chrome, gestes tactiles, clavier et arrêt de session |
| Un technicien voit l’écran Android | Bonne avec consentement à chaque partage | Application Android native, affichage seul et arrêt local |
| Un technicien manipule Android | Variable selon le matériel et les règles de distribution | Évaluer les API des constructeurs sur le parc concerné |
| Déverrouiller un téléphone sans intervention | Hors périmètre du pilote | Aucun accès permanent à l’écran via les API ordinaires de projection |

## Piloter un poste depuis Android

La [console](../cmd/directory/web/) possède déjà l’annuaire adaptatif, les rôles par organisation, la double authentification, les passkeys et le [lecteur WebRTC](../cmd/directory/web/viewer.js). Conserver le même domaine HTTPS, les tickets de session et le relais TURN/TLS. Le pilote garde sa limite d’une intervention simultanée par contrôleur. Sur réseau mobile, vérifier que l’IP de sortie est autorisée pour la console **et** le relais. Une sortie VPN fixe de l’équipe convient au [pilote restreint](port-partage.md).

**Essai réalisé** — Chromium en émulation tactile, en français, avec un poste fictif et un écran simulé de 1 920 × 1 080. À 360 × 800, 390 × 844, 800 × 360 et 1 024 × 768, l’annuaire tient dans la largeur et les boutons de connexion et de sortie sont visibles. Le bouton de sortie mesure 30 pixels CSS de haut. Agrandir les zones tactiles et viser [48 dp](https://developer.android.com/guide/topics/ui/accessibility/apps) sur appareil. Cet essai de mise en page ne valide ni le décodage vidéo ni le clavier Android.

### Développement proposé

1. **Installation** — Ajouter le [manifeste Web](https://web.dev/articles/install-criteria), les icônes et leurs routes au [contrôleur](../cmd/directory/directory.go). Ouvrir la racine du site sans secret dans l’URL. Conserver les protections de session et exclure du cache hors ligne les API, données du parc, tickets et médias. Chaque installation sur site utilise sa propre origine HTTPS.
2. **Commandes tactiles** — Adapter [les gestes de TailRemote 2.4.0](https://github.com/LewisOrton/tailremote/blob/b75aa6816339f813523d1e7cfd919dca2cec2ce3/web/input-touch.js) sous AGPL. Distinguer clic, appui long, déplacement, défilement à deux doigts et zoom local. Différer le clic pour éviter qu’un pincement ne déclenche une action sur le PC. Garder la sortie accessible en plein écran.
3. **Clavier** — Tester le clavier virtuel, les accents et les touches spéciales. Le [client WeRemote](https://github.com/weaccess/tailremote/blob/42763b65ba335f774fbb293c595c84e0604de547/windows/host/rtc/Session.cpp) accepte les entrées binaires 1 à 6. Le texte Unicode de TailRemote 2.4 utilise le type 7. Le négocier explicitement avec un client compatible avant de l’envoyer. Le partage du presse-papiers reste soumis à son autorisation distincte.
4. **Mobilité** — Libérer les touches et boutons lors d’une interruption. Sur perte de session, fermer le lecteur et demander une nouvelle connexion autorisée. Tester au moins deux appareils physiques, en Wi-Fi puis 4G/5G, avec rotation, verrouillage, retour au premier plan, H.264 et H.265 si disponible. Mesurer le délai entre accord et première image effectivement affichée. Vérifier la révocation et l’isolation des organisations.

Pour Google Play, envisager ensuite une [Trusted Web Activity](https://developer.chrome.com/docs/android/trusted-web-activity/overview) signée. Chaque origine doit prouver son association avec l’application via Digital Asset Links. La PWA reste plus simple à distribuer sur des domaines clients indépendants. Le dépôt TailRemote 2.4.0 examiné ne contient aucun projet Android Gradle réutilisable.

## Assister un téléphone Android

Développer une application Kotlin. Conserver le code d’inscription à usage unique et le certificat client avec une clé privée dans [Android Keystore](https://developer.android.com/privacy-and-security/keystore). Étendre l’annuaire avec la plateforme et des capacités distinctes pour le partage en lecture seule et la commande. Le [contrôleur actuel](../cmd/directory/consent.go) attend `control-v2` pour la prise en main. Un téléphone qui partage seulement sa vidéo doit refuser les entrées côté agent.

Le premier prototype peut relier [MediaProjection](https://developer.android.com/media/grow/media-projection) à un encodeur H.264 et tester le portage de TailRTC via le NDK avec le transport WSS existant. Les points à valider sont la compatibilité du flux encodé, les changements d’orientation et la consommation. Le partage nécessite un accord Android par session et un [service de premier plan](https://developer.android.com/develop/background-work/services/fgs/service-types) de type `mediaProjection`, avec notification et arrêt local. Libérer les ressources à l’arrêt. À partir d’Android 15 QPR1, le verrouillage interrompt la projection. Les fenêtres [protégées](https://developer.android.com/reference/android/view/WindowManager.LayoutParams#FLAG_SECURE) doivent le rester.

La projection ne donne aucun droit de commande. Pour un parc géré, vérifier les fonctions de support distant du constructeur avec les modèles et licences prévus. Avant toute publication, valider les déclarations de confidentialité et de service de premier plan. Si un [service d’accessibilité](https://developer.android.com/guide/topics/ui/accessibility/service) est envisagé, examiner séparément son adéquation et les [règles Google Play](https://support.google.com/googleplay/android-developer/answer/10964491) en vigueur. L’acceptation sur le magasin reste à confirmer.
