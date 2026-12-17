import { Link } from "react-router-dom";
import "./Landing.css";

interface LegalPageProps {
  page: "privacy" | "terms";
}

export function LegalPage({ page }: LegalPageProps) {
  return (
    <main className="card lp-legal">
      <Link to="/">Flow AI Agent</Link>
      <h1>{page === "privacy" ? "Privacy Policy" : "Terms of Service"}</h1>
      {page === "privacy" ? <PrivacyPolicy /> : <TermsOfService />}
      <section>
        <h2>Contact</h2>
        <p>For help or requests about your account or data, contact your Flow workspace administrator or the AA&amp;CC representative who provided your workspace.</p>
      </section>
    </main>
  );
}

function PrivacyPolicy() {
  return (
    <>
      <p>Flow AI Agent helps workspace members work with their connected business accounts through web chat and LINE.</p>
      <section>
        <h2>Data we access and why</h2>
        <p>Google sign-in uses your account identifier and verified email address to identify your Flow account. When you grant access to Google Workspace, Flow uses authorized data to perform tasks you request. For example, it can find files in Drive, read or create Docs, summarize Gmail messages, prepare email replies, or help manage Calendar events. The actions available depend on the permissions you grant and your worker’s settings.</p>
      </section>
      <section>
        <h2>How data is processed</h2>
        <p>Flow sends the task and relevant material to the AI model configured for your worker to generate the requested result. Results go back to the web chat or linked LINE account used for the task. Actions such as sending email or editing an existing document require approval in Flow.</p>
        <p>Flow AI Agent’s use and transfer of information received from Google APIs adheres to the <a href="https://developers.google.com/terms/api-services-user-data-policy">Google API Services User Data Policy</a>, including the Limited Use requirements.</p>
      </section>
      <section>
        <h2>Storage and account controls</h2>
        <p>Flow stores connection credentials encrypted and keeps recent conversation context temporarily. Workspace settings, schedules, execution status, and result references may be retained so Flow can run scheduled tasks and report their outcomes. Documents, email, and events created in Google Workspace remain in the corresponding Google account.</p>
        <p>You can disconnect an integration in Flow or revoke Google access in <a href="https://myaccount.google.com/connections">your Google Account</a>. For help with access or deletion requests, use the contact information below.</p>
      </section>
    </>
  );
}

function TermsOfService() {
  return (
    <>
      <p>Flow AI Agent provides AI-assisted tools for business tasks through web chat and LINE.</p>
      <section>
        <h2>Accounts and connected services</h2>
        <p>Use Flow only with accounts and information you are authorized to access. Keep your sign-in details and API keys secure. Your use of connected services is subject to their own terms and your organization’s policies.</p>
      </section>
      <section>
        <h2>Review AI results and actions</h2>
        <p>AI-generated results can be incomplete or inaccurate. Check sources before relying on a result, and review the details before approving an external action. Manage or pause schedules that you no longer need.</p>
      </section>
      <section>
        <h2>Privacy</h2>
        <p>See the <Link to="/privacy">Privacy Policy</Link> for how Flow uses account and integration data.</p>
      </section>
    </>
  );
}
