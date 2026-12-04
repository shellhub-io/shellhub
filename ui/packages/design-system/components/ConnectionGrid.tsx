/**
 * Animated backdrop of lines and nodes suggesting a mesh of connections. Decoration only:
 * it is aria-hidden, so nothing a reader needs may be placed inside it.
 */
export function ConnectionGrid() {
  return (
    <div className="connection-grid" aria-hidden="true">
      <div
        className="connection-line"
        style={{ top: "15%", left: 0, width: "55%", animationDelay: "0s" }}
      />
      <div
        className="connection-line"
        style={{
          top: "35%",
          left: "25%",
          width: "75%",
          animationDelay: "1.5s",
        }}
      />
      <div
        className="connection-line"
        style={{
          top: "55%",
          left: "10%",
          width: "50%",
          animationDelay: "0.8s",
        }}
      />
      <div
        className="connection-line"
        style={{
          top: "75%",
          left: "35%",
          width: "65%",
          animationDelay: "2.2s",
        }}
      />
      <div
        className="connection-line"
        style={{ top: "90%", left: "5%", width: "40%", animationDelay: "3s" }}
      />
      <div
        className="connection-line-v"
        style={{ left: "20%", top: 0, height: "60%", animationDelay: "0.5s" }}
      />
      <div
        className="connection-line-v"
        style={{
          left: "45%",
          top: "15%",
          height: "85%",
          animationDelay: "1.8s",
        }}
      />
      <div
        className="connection-line-v"
        style={{ left: "70%", top: "5%", height: "55%", animationDelay: "3s" }}
      />
      <div
        className="connection-line-v"
        style={{
          left: "85%",
          top: "20%",
          height: "70%",
          animationDelay: "0.3s",
        }}
      />
      <div
        className="connection-dot"
        style={{ top: "15%", left: "20%", animationDelay: "0.3s" }}
      />
      <div
        className="connection-dot"
        style={{ top: "35%", left: "45%", animationDelay: "1.2s" }}
      />
      <div
        className="connection-dot"
        style={{ top: "55%", left: "20%", animationDelay: "2s" }}
      />
      <div
        className="connection-dot"
        style={{ top: "35%", left: "70%", animationDelay: "0.8s" }}
      />
      <div
        className="connection-dot"
        style={{ top: "75%", left: "45%", animationDelay: "2.5s" }}
      />
      <div
        className="connection-dot"
        style={{ top: "55%", left: "85%", animationDelay: "1.5s" }}
      />
      <div
        className="connection-dot"
        style={{ top: "90%", left: "70%", animationDelay: "3.2s" }}
      />
    </div>
  );
}
