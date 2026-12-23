package pro.weaccess.assist;

import com.google.firebase.messaging.FirebaseMessagingService;
import com.google.firebase.messaging.RemoteMessage;

// Data-only hints. No URL, identity, credential, screen capture or control
// instruction is ever taken from a push. Consent still uses the normal UI.
public final class CloudMessageService extends FirebaseMessagingService {
    @Override public void onNewToken(String token) {
        Session.ui.post(()->PhoneDirectory.get(this).alerts.renewed());
    }
    @Override public void onMessageReceived(RemoteMessage message) {
        Session.ui.post(()->PhoneDirectory.get(this).signal(message.getFrom(),
            message.getData().get("binding"),message.getData().get("event"),message.getSentTime()));
    }
}
