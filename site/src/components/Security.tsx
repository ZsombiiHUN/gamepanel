const items = [
  ['Files stay inside their server', 'A booby-trapped file can’t trick the panel into reading outside the server’s folder, the kind of bug behind past Wings security issues.'],
  ['Settings can’t run commands', 'What you or a helper type into server settings is checked, and never run as a command.'],
  ['Servers can’t reach each other', 'Each game server runs walled off, so a hacked one can’t touch your other servers or your home network.'],
  ['Logins that hold up', 'Passwords are checked against known leaks, two-factor comes with recovery codes, and repeated wrong guesses lock the account.'],
  ['Helpers see only what you share', 'A friend you add to one server can’t even see that your other servers exist.'],
  ['Tested on every change', 'Automated tests, including a real browser clicking through the panel, run on every change.'],
];

export function Security() {
  return (
    <section id="security" className="rule">
      <div className="wrap pad split">
        <div className="split-head">
          <h2>Locked down before you change a setting</h2>
          <p className="lead">
            Game panels are a favourite target. GamePanel starts safe, and every safeguard has a test. For the
            details, each one is mapped to OWASP ASVS 5.0.0.
          </p>
        </div>
        <dl className="defs">
          {items.map(([title, body]) => (
            <div key={title}><dt>{title}</dt><dd>{body}</dd></div>
          ))}
        </dl>
      </div>
    </section>
  );
}
