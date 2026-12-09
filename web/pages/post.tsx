import { useRoute } from "preact-iso";

export default function Post() {
  const { params } = useRoute();
  return (
    <main>
      <h1>Post: {params.id}</h1>
      <p>Route params come from preact-iso.</p>
    </main>
  );
}
