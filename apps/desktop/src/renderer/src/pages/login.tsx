import { useConfigStore } from "@multica/core/config";
import { LoginPage } from "@multica/views/auth";
import { DragStrip } from "@multica/views/platform";
import { MulticaIcon } from "@multica/ui/components/common/multica-icon";

export function DesktopLoginPage() {
  const ldapEnabled = useConfigStore((state) => state.ldapEnabled);
  const handleGoogleLogin = () => {
    // Ask main to mint a one-time nonce and open the web login page in the
    // default browser. The deep-link callback is accepted only with that nonce.
    void window.desktopAPI.startBrowserLogin();
  };

  return (
    <div className="flex h-screen flex-col">
      <DragStrip />
      <LoginPage
        logo={<MulticaIcon mode="intro" size={48} />}
        onSuccess={() => {
          // Auth store update triggers AppContent re-render → shows DesktopShell.
          // Initial workspace navigation happens in routes.tsx via IndexRedirect.
        }}
        onGoogleLogin={handleGoogleLogin}
        // Unlike Google, directory login needs no browser handoff: it is a form
        // submit to our own API, so it completes in-app exactly like the email
        // code flow does.
        ldap={{ enabled: ldapEnabled }}
      />
    </div>
  );
}
