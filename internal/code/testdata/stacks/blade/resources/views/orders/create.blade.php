<form method="POST" action="/orders">
  @csrf
  <input type="hidden" name="_token" value="abc">
  <input type="text" name="client_id">
  <input type="number" name="total">
  <input type="submit" value="Save">
</form>
<form method="POST" action="{{ url('/orders/1') }}">
  @csrf
  @method('PUT')
  <input type="number" name="total">
</form>
