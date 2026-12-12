from rest_framework.decorators import api_view
from rest_framework.views import APIView
from rest_framework.viewsets import ModelViewSet, ReadOnlyModelViewSet
from .models import Order, OrderItem
from .serializers import OrderCreateSerializer, OrderSerializer


@api_view(['GET'])
def list_orders(request):
    return Order.objects.filter(status='open')


def create_order(request):
    ser = OrderCreateSerializer(data=request.data)
    ser.is_valid(raise_exception=True)
    return Order.objects.create(**ser.validated_data)


class OrderDetailView(APIView):
    serializer_class = OrderSerializer

    def get(self, request, pk):
        return OrderItem.objects.filter(order_id=pk)

    def delete(self, request, pk):
        return Order.objects.filter(id=pk).delete()


class OrderViewSet(ModelViewSet):
    serializer_class = OrderSerializer
    queryset = Order.objects.all()


class AuditViewSet(ReadOnlyModelViewSet):
    queryset = OrderItem.objects.all()
