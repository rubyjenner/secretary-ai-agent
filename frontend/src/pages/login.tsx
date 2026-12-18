import { ReactNode, useEffect, useState } from "react";
import { api } from "../api";
import { t } from "../i18n";

type Me = { email: string; role: string };

// Wraps the platform (ส่วนกลาง) pages: shows a login form until a valid session exists.
export function RequireAdmin({ children }: { children: ReactNode }) {
  const [me, setMe] = useState<Me | null>(null);
  const [checked, setChecked] = useState(false);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api<Me>("/api/auth/me")
      .then(setMe)
      .catch(() => setMe(null))
      .finally(() => setChecked(true));
  }, []);

  const login = async () => {
    setBusy(true);
    setError("");
    try {
      setMe(await api<Me>("/api/auth/login", { method: "POST", body: JSON.stringify({ email, password }) }));
      setPassword("");
    } catch (e) {
      setError(e instanceof Error ? e.message : t("เข้าสู่ระบบไม่สำเร็จ"));
    } finally {
      setBusy(false);
    }
  };

  const logout = async () => {
    await api("/api/auth/logout", { method: "POST" }).catch(() => undefined);
    setMe(null);
  };

  if (!checked) return <p className="lead">{t("กำลังตรวจสอบการเข้าสู่ระบบ...")}</p>;

  if (!me) {
    return (
      <>
        <h1>{t("เข้าสู่ระบบส่วนกลาง")}</h1>
        <p className="lead">{t("สำหรับทีมผู้ดูแลระบบเท่านั้น")}</p>
        <div className="form">
          <label>{t("อีเมล")}<input type="email" autoComplete="username" value={email} onChange={(e) => setEmail(e.target.value)} />
          </label>
          <label>{t("รหัสผ่าน")}<input
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && email && password && login()}
            />
          </label>
          {error && <p className="error">{error}</p>}
          <button className="primary" onClick={login} disabled={busy || !email || !password}>{t("เข้าสู่ระบบ")}</button>
        </div>
      </>
    );
  }

  return (
    <>
      <div className="bar">
        <span>{me.email}</span>
        <button onClick={logout}>{t("ออกจากระบบ")}</button>
      </div>
      {children}
    </>
  );
}
