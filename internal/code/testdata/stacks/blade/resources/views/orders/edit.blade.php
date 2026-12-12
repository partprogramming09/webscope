<form method="POST" action="{{ route('orders.update', $order->id) }}">
  @csrf
  @method('PUT')
  <input type="number" name="total">
</form>
