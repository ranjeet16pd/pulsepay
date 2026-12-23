import { useState } from 'react';
import Upload from './sections/Upload';
import Payouts from './sections/Payouts';
import Webhooks from './sections/Webhooks';
import Stress from './sections/Stress';

const tenants = ['t_demo_a', 't_demo_b'];

export default function App() {
  const [tenant, setTenant] = useState(tenants[0]);
  return (
    <div className="page">
      <header className="topbar">
        <h1>PulsePay</h1>
        <label>
          Tenant{' '}
          <select value={tenant} onChange={(e) => setTenant(e.target.value)}>
            {tenants.map((t) => (
              <option key={t} value={t}>
                {t}
              </option>
            ))}
          </select>
        </label>
      </header>
      <main>
        <section className="panel">
          <h2>Batch upload</h2>
          <Upload tenant={tenant} />
        </section>
        <section className="panel">
          <h2>Payouts</h2>
          <Payouts tenant={tenant} />
        </section>
        <section className="panel">
          <h2>Webhooks</h2>
          <Webhooks tenant={tenant} />
        </section>
        <section className="panel">
          <h2>Stress tests</h2>
          <Stress />
        </section>
      </main>
    </div>
  );
}
