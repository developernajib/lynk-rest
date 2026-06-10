import { useState } from "react";

import { api, clearTokens, type User } from "./api";
import Login from "./pages/Login";
import Notes from "./pages/Notes";

export default function App() {
  const [user, setUser] = useState<User | null>(null);

  async function logout() {
    try {
      await api.logout();
    } finally {
      clearTokens();
      setUser(null);
    }
  }

  if (!user) {
    return <Login onLogin={setUser} />;
  }

  return (
    <div className="shell">
      <header>
        <strong>lynk-rest</strong>
        <span>
          {user.full_name} ({user.email})
        </span>
        <button onClick={logout}>Log out</button>
      </header>
      <Notes />
    </div>
  );
}
